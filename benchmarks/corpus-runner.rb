# frozen_string_literal: true

require "cgi"
require "yaml"
require "json"
require "digest"
require_relative "corpus-parity"

operation, *names = ARGV
manifest = YAML.safe_load_file(ENV.fetch("CORPUS_MANIFEST"))
projects = manifest.fetch("projects").to_h do |entry|
  name = entry.fetch("name")
  abort "invalid project name #{name.inspect}" unless name.match?(/\A[a-z0-9][a-z0-9-]*\z/)
  abort "#{name} needs a full commit SHA" unless entry.fetch("ref").match?(/\A[0-9a-f]{40}\z/)
  layers = [manifest.fetch("defaults", {}), entry["profile"] ? manifest.fetch("profiles").fetch(entry.fetch("profile")) : {}, entry]
  project = layers.reduce({}, :merge)
  project["env"] = layers.map { |layer| layer.fetch("env", {}) }.reduce({}, :merge)
  abort "#{name} must enable container mode" unless project.fetch("container", false) == true
  localhost_service = project["localhost_service"]
  if project.key?("localhost_service") && (!localhost_service.is_a?(String) || !project.fetch("services", []).include?(localhost_service))
    abort "#{name} localhost_service must be a requested service"
  end
  if project.key?("blocked") && (!project["blocked"].is_a?(String) || project["blocked"].empty?)
    abort "#{name} blocked must be a nonempty reason"
  end
  [name, project]
end
abort "duplicate project name" unless projects.size == manifest.fetch("projects").size
names = projects.keys if names.empty?
names.each { |name| projects.fetch(name) }
project = projects.fetch(names.first)
dir = ENV.fetch("CORPUS_EVIDENCE", "/evidence")

case operation
when "list"
  puts names
when "services"
  puts project.fetch("services", [])
when "container-options"
  puts project["localhost_service"], project["blocked"]
when "matrix", "provision-report"
  expected_mode, report = (operation == "provision-report") ? %w[provision provisioning.json] : %w[run matrix.json]
  rows = names.map do |name|
    project_dir = File.join(dir, name)
    bridge_error = File.join(project_dir, "bridge-error.txt")
    if File.file?(bridge_error)
      next projects.fetch(name).slice("repo", "ref", "scope").merge("project" => name, "operation" => expected_mode, "status" => "blocked", "reason" => File.read(bridge_error).strip)
    end
    row = JSON.parse(File.read(File.join(project_dir, "result.json")))
    raise "wrong project in #{name}/result.json" unless row.fetch("project") == name
    raise "wrong operation in #{name}/result.json" unless row.fetch("operation") == expected_mode
    row
  end
  File.write(File.join(dir, report), JSON.pretty_generate(rows) + "\n")
  if operation == "matrix"
    lines = ["| Project | Scope | Stock 1 | Stock 2 | Plur | Status |", "| --- | --- | --- | --- | --- | --- |"]
    details = []
    rows.each do |row|
      name = row.fetch("project")
      results = %w[stock-1 stock-2 plur].map do |label|
        run = row.fetch("runs", {})[label]
        next "—" unless run
        completion = if run["signal"]
          "signal #{run["signal"]}"
        elsif run["exit_status"].nil?
          "exit unavailable"
        else
          "exit #{run["exit_status"]}"
        end
        report = run["report"]
        next "#{completion}, incomplete" unless report
        counts = ["#{report["count"]} tests", "#{report["failures"]} failed", "#{report["errors"]} errors", "#{report["skipped"]} skipped"]
        counts << "#{report["assertions"]} assertions" if report["assertions"].is_a?(Numeric)
        counts.push(completion).join(", ")
      end
      scope = row.fetch("scope", "").split.join(" ").gsub("|", "&#124;")
      lines << "| [#{name}](#{name}/) | #{scope} | #{results.join(" | ")} | #{row.fetch("status")} |"

      explanation = []
      differences = row.fetch("differences", [])
      explanation << "differs in #{differences.join(", ")}" unless differences.empty?
      explanation << row["reason"].split.join(" ") if row["reason"]
      unless explanation.empty?
        evidence = File.file?(File.join(dir, name, "bridge-error.txt")) ? "bridge-error.txt" : "result.json"
        details << "- [#{name}](#{name}/#{evidence}) — #{CGI.escapeHTML(explanation.join(". "))}"
      end
    end
    lines.concat(["", "### Comparison details", "", *details]) unless details.empty?
    File.write(File.join(dir, "matrix.md"), lines.join("\n") + "\n")
  end
  rows.each { |row| puts "#{row.fetch("project")}: #{row.fetch("status")} #{row["reason"]}" }
when "run", "provision"
  if project["blocked"]
    result = project.slice("repo", "ref", "scope").merge("project" => names.first, "operation" => operation, "status" => "blocked", "reason" => project["blocked"])
    File.write(File.join(dir, "result.json"), JSON.pretty_generate(result) + "\n")
    exit
  end
  checkout = ENV.fetch("CORPUS_CHECKOUT")
  evidence = File.expand_path(dir)
  name = project.fetch("name")
  services = project.fetch("services", [])
  service_env = {}
  service_env["DATABASE_URL"] = "postgres://postgres@postgres:5432" if services.intersect?(%w[postgres pgvector])
  service_env["REDIS_URL"] = "redis://redis:6379/0" if services.include?("redis")
  project_env = service_env.merge(project.fetch("env", {}).transform_values { |value| value&.to_s }).merge("MISE_RUBY_COMPILE" => "false")
  result = project.slice("name", "repo", "ref", "subdir", "services", "localhost_service", "scope", "workers", "profile")
  result["env"] = project_env
  result["project"] = name
  result["operation"] = operation
  result["environment"] = %w[CORPUS_HOST_NAME CORPUS_HOST_OS CORPUS_HOST_ARCH CORPUS_IMAGE_ARCH CORPUS_RUNTIME CORPUS_RUN_ID CORPUS_IMAGE_ID CORPUS_PLUR_REV].to_h { |key| [key, ENV[key]] }
  result["manifest_sha256"] = Digest::SHA256.file(ENV.fetch("CORPUS_MANIFEST")).hexdigest
  result["steps"] = []
  run_step = lambda do |label, *cmd|
    log_name = "#{label}.log"
    started = Process.clock_gettime(Process::CLOCK_MONOTONIC)
    ok = File.open(File.join(evidence, log_name), "w") do |log|
      system("timeout", "--kill-after=20s", "1200", *cmd, out: log, err: [:child, :out])
    end
    result["steps"] << {step: label, command: cmd, log: log_name, seconds: (Process.clock_gettime(Process::CLOCK_MONOTONIC) - started).round(3), exit: $?.exitstatus}
    raise "#{label} failed (see #{log_name})" unless ok
  end
  begin
    ENV.update(project_env)
    Dir.chdir(checkout)
    run_step.call("git-init", "git", "init", "--quiet")
    run_step.call("fetch", "git", "fetch", "--depth=1", project.fetch("repo"), project.fetch("ref"))
    run_step.call("checkout", "git", "checkout", "--quiet", "--detach", "FETCH_HEAD")
    result["checkout_sha"] = IO.popen(["git", "rev-parse", "HEAD"], &:read).strip
    raise "checkout differs from pinned commit" unless result["checkout_sha"] == project.fetch("ref")
    project.fetch("patches", []).each_with_index do |patch, i|
      run_step.call("patch-#{i}", "git", "apply", File.join(ENV.fetch("PLUR_ROOT"), "benchmarks", patch))
    end
    Dir.chdir(project.fetch("subdir", "."))
    if project["post_checkout"]
      run_step.call("post-checkout", "sh", "-ec", project.fetch("post_checkout"))
    end
    run_step.call("tools", "mise", "install", *project.fetch("tools", ["ruby"]))
    run_step.call("project-ruby", "ruby", "-rrbconfig", "-e",
      'puts RUBY_DESCRIPTION, RbConfig.ruby; abort "Ruby must be installed by mise" unless File.realpath(RbConfig.ruby).start_with?("/mise/installs/ruby/"); abort "Ruby pin mismatch" if ARGV.first && ARGV.first != RUBY_VERSION',
      *Array(ENV["MISE_RUBY_VERSION"]))
    if project["yarn"]
      run_step.call("yarn", "npm", "install", "--global", "--prefix", "/mise/yarn", "yarn@#{project.fetch("yarn")}")
    end
    run_step.call("versions", "sh", "-ec", "command -v plur; plur --version; echo; ruby -v; bundle -v; uname -sm")
    if project["bundle_platforms"]
      run_step.call("platforms", "bundle", "lock", "--add-platform", *project.fetch("bundle_platforms"))
    end
    run_step.call("bundle", "bundle", "install", "--jobs", "4", "--retry", "2")
    run_step.call("resolved-lockfile", "bundle", "exec", "ruby", "-rbundler", "-e", "print Bundler.default_lockfile.read")
    result["lockfile_sha256"] = Digest::SHA256.file(File.join(evidence, "resolved-lockfile.log")).hexdigest
    expand = ->(args) { args.map { |arg| arg.gsub("{workers}", project.fetch("workers", 4).to_s) } }
    project.fetch("prepare", []).each_with_index do |step, i|
      run_step.call("prepare-#{i + 1}", *expand.call(step.fetch("cmd")))
    end
    rake_files = nil
    if project["files_from_rake"]
      stock = project.fetch("serial")
      unless stock.length == 4 && stock.first(3) == %w[bundle exec rake] && stock.last.match?(/\A[\w:]+\z/)
        raise "files_from_rake requires a single stock bundle exec rake task"
      end
      helper = File.join(ENV.fetch("PLUR_ROOT"), "benchmarks", "corpus-rake-files.rb")
      run_step.call("rake-files", "bundle", "exec", "ruby", helper, stock.last)
      line = File.foreach(File.join(evidence, "rake-files.log")).find { |entry| entry.start_with?("rake-files: ") }
      raise "Rake file selection missing from rake-files.log" unless line
      rake_files = JSON.parse(line.delete_prefix("rake-files: "))
      result["upstream_file_count"] = rake_files.size
      result["selected_file_count"] = rake_files.size
    end
    run_step.call("tree", "git", "status", "--porcelain")
    run_step.call("setup-diff", "git", "diff", "--no-ext-diff", "HEAD")
    if operation == "provision"
      result["status"] = "provisioned"
    else
      if project.key?("rspec_replay_seeds")
        replay = {seeds: project.fetch("rspec_replay_seeds"), workers: project.fetch("workers", 4)}
      end
      serial = expand.call(project.fetch("serial"))
      parallel = expand.call(project.fetch("parallel"))
      parallel.concat(rake_files) if rake_files
      result.merge!(CorpusParity.run(project.fetch("framework", "rspec"),
        serial: serial, parallel: parallel,
        chdir: Dir.pwd, evidence_dir: evidence, timeout: project.fetch("timeout", 1200), replay: replay,
        stock_2_env: project.fetch("stock_2_env", {}).transform_values { |value| value&.to_s }).transform_keys(&:to_s))
      if project["commands"]
        params = project.fetch("parameter-lists", []).flat_map { |list| ["--parameter-list", list.fetch("var"), list.fetch("values").to_s] }
        run_step.call("hyperfine", "hyperfine", "--shell", "none", "--show-output", "--warmup", project.fetch("warmup", 1).to_s,
          "--runs", project.fetch("runs", 5).to_s, *params, "--export-json", File.join(evidence, "hyperfine.json"), *project.fetch("commands"))
      end
    end
  rescue RuntimeError, SystemCallError => e
    result.merge!("status" => "blocked", "reason" => e.message)
  end
  File.write(File.join(evidence, "result.json"), JSON.pretty_generate(result) + "\n")
else
  abort "unknown corpus operation #{operation.inspect}"
end
