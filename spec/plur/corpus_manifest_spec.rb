require "spec_helper"
require "json"
require "yaml"

RSpec.describe "Container benchmark manifest" do
  let(:runner) { ROOT_PATH.join("benchmarks", "corpus-runner.rb").to_s }

  def invoke(manifest, *args, env: {})
    Open3.capture3({"CORPUS_MANIFEST" => manifest.to_s}.merge(env), RbConfig.ruby, runner, *args)
  end

  it "selects pinned projects and resolves their service profiles" do
    manifest = ROOT_PATH.join("benchmarks", "corpus.yml")
    stdout, stderr, status = invoke(manifest, "list", "rack", "cfp-app")
    expect(status).to be_success, stderr
    expect(stdout.lines(chomp: true)).to eq(%w[rack cfp-app])
    expect(invoke(manifest, "services", "rack").first).to be_empty
    expect(invoke(manifest, "services", "cfp-app").first.lines(chomp: true)).to include("postgres")
    expect(invoke(manifest, "list", "missing").last).not_to be_success
  end

  it "allows localhost networking only for a requested service" do
    manifest = ROOT_PATH.join("benchmarks", "corpus.yml")
    expect(invoke(manifest, "container-options", "mastodon").first.lines(chomp: true)).to eq(["redis", "false"])
    expect(invoke(manifest, "container-options", "cfp-app").first.lines(chomp: true)).to eq(["", "false"])
    mastodon = YAML.safe_load_file(manifest).fetch("projects").find { |project| project.fetch("name") == "mastodon" }
    expect(mastodon.fetch("env")).to include("REDIS_URL" => nil, "REDIS_HOST" => nil)

    Dir.mktmpdir("corpus-localhost-", ROOT_PATH.join("tmp")) do |dir|
      path = File.join(dir, "manifest.yml")
      project = {"name" => "example", "ref" => "a" * 40, "services" => ["postgres"], "localhost_service" => "redis"}
      File.write(path, YAML.dump("defaults" => {"container" => true}, "projects" => [project]))
      _, stderr, status = invoke(path, "list")
      expect(status).not_to be_success
      expect(stderr).to include("localhost_service must be a requested service")
    end
  end

  it "opts only Open Food Network into sandboxed Chromium with the full spec scope" do
    manifest = ROOT_PATH.join("benchmarks", "corpus.yml")
    expect(invoke(manifest, "container-options", "openfoodnetwork").first.lines(chomp: true)).to eq(["", "true"])
    entries = YAML.safe_load_file(manifest).fetch("projects")
    browser_projects = entries.select { |entry| entry["sandboxed_chromium"] }
    expect(browser_projects.map { |entry| entry.fetch("name") }).to eq(["openfoodnetwork"])
    project = browser_projects.first
    expect(project.fetch("serial")).to eq(%w[bundle exec rspec spec])
    expect(project.fetch("parallel")).to eq(%w[plur --verbose spec --first-is-1 -n {workers}])
  end

  it "rejects mutable upstream references before provisioning" do
    Dir.mktmpdir("corpus-manifest-", ROOT_PATH.join("tmp")) do |dir|
      path = File.join(dir, "manifest.yml")
      File.write(path, YAML.dump("projects" => [{"name" => "example", "ref" => "main"}]))
      _, stderr, status = invoke(path, "list")
      expect(status).not_to be_success
      expect(stderr).to include("full commit SHA")
    end
  end

  it "explains assertion differences and incomplete commands in the parity matrix" do
    manifest = ROOT_PATH.join("benchmarks", "corpus.yml")
    Dir.mktmpdir("corpus-matrix-", ROOT_PATH.join("tmp")) do |dir|
      report = {"count" => 1, "assertions" => 0, "failures" => 0, "errors" => 0, "skipped" => 0}
      completed = {"exit_status" => 0, "report" => report}
      different = {
        "project" => "rack", "operation" => "run", "status" => "different", "differences" => ["assertions"],
        "runs" => {"stock-1" => completed, "stock-2" => completed,
                   "plur" => completed.merge("report" => report.merge("assertions" => 2))}
      }
      blocked = {
        "project" => "backspin", "operation" => "run", "status" => "blocked",
        "reason" => "Command failed | see log\nNext line",
        "runs" => {"stock-1" => {"exit_status" => nil, "signal" => 9},
                   "stock-2" => {"exit_status" => 124}, "plur" => {"exit_status" => nil}}
      }
      [different, blocked].each do |row|
        project_dir = File.join(dir, row.fetch("project"))
        Dir.mkdir(project_dir)
        File.write(File.join(project_dir, "result.json"), JSON.generate(row))
      end

      _, stderr, status = invoke(manifest, "matrix", "rack", "backspin", env: {"CORPUS_EVIDENCE" => dir})
      expect(status).to be_success, stderr
      markdown = File.read(File.join(dir, "matrix.md"))
      expect(markdown).to include("0 assertions", "2 assertions", "signal 9, incomplete",
        "exit 124, incomplete", "exit unavailable, incomplete",
        "[rack](rack/result.json) — differs in assertions",
        "[backspin](backspin/result.json) — Command failed | see log Next line")
      expect(JSON.parse(File.read(File.join(dir, "matrix.json")))).to eq([different, blocked])
    end
  end

  it "keeps provisioning outcomes out of the parity matrix" do
    manifest = ROOT_PATH.join("benchmarks", "corpus.yml")
    Dir.mktmpdir("corpus-provision-", ROOT_PATH.join("tmp")) do |dir|
      Dir.mkdir(File.join(dir, "rack"))
      result = {"project" => "rack", "operation" => "provision", "status" => "provisioned"}
      File.write(File.join(dir, "rack", "result.json"), JSON.generate(result))
      env = {"CORPUS_EVIDENCE" => dir}

      _, stderr, status = invoke(manifest, "provision-report", "rack", env: env)
      expect(status).to be_success, stderr
      expect(JSON.parse(File.read(File.join(dir, "provisioning.json")))).to eq([result])

      _, stderr, status = invoke(manifest, "matrix", "rack", env: env)
      expect(status).not_to be_success
      expect(stderr).to include("wrong operation")
      expect(File.exist?(File.join(dir, "matrix.json"))).to be false
    end
  end
end
