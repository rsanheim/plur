require_relative "corpus-rspec-replay"

module CorpusParity
  class InvalidReport < StandardError; end

  RSPEC_SUMMARY = /^(\d+) examples?, (\d+) failures?(?:, (\d+) pending)?(?:, (\d+) errors? occurred outside of examples)?$/
  RSPEC_FAILURE_LIST_FOOTER = /\n[ \t]*\n(?=Randomized with seed \d+$|Finished in .*? \(files took .*? to load\)$|Coverage report generated for |Stopped processing SimpleCov|#{RSPEC_SUMMARY})/
  MINITEST_SUMMARY = /^(\d+) runs?, (\d+) assertions?, (\d+) failures?, (\d+) errors?, (\d+) skips?$/
  TEST_UNIT_SUMMARY = /^(\d+) tests?, \d+ assertions?, (\d+) failures?, (\d+) errors?, \d+ pendings?, \d+ omissions?, \d+ notifications?$/

  def self.parse(framework, stdout, stderr, status)
    stdout, stderr = [stdout, stderr].map { |out| out.gsub(/\e\[[\d;]*m/, "").gsub("\r\n", "\n") }
    if status.nil? || (70..79).cover?(status) || status >= 124 ||
        [stdout, stderr].any? { |out| out.match?(/terminated abnormally|exited without an? (?:RSpec|Minitest) completion report|interrupted by SIG/i) }
      raise InvalidReport, "command did not complete normally (exit #{status.inspect})"
    end

    case framework
    when "rspec"
      summaries = stdout.scan(RSPEC_SUMMARY)
      raise InvalidReport, "expected one RSpec summary, found #{summaries.size}" unless summaries.one?

      count, failures, skipped, outside_errors = summaries.first.map(&:to_i)
      raise InvalidReport, "#{outside_errors} RSpec errors outside examples" if outside_errors.positive?

      lists = stdout.split(/^Failed examples:\n/, -1)
      raise InvalidReport, "multiple RSpec failure lists" if lists.size > 2

      list = lists[1].to_s.lstrip.split(RSPEC_FAILURE_LIST_FOOTER, 2).first.to_s
      # A blank line can occur inside a description. An unindented block after
      # it, other than the next rerun or a known footer, has no reliable boundary.
      if list.match?(/\n[ \t]*\n(?!rspec )(?=\S)/)
        raise InvalidReport, "ambiguous text after an RSpec failure record"
      end
      ids = list.split(/(?=^rspec )/).map do |record|
        command, _, description = record.partition(" # ")
        target = command.start_with?("rspec ") ? command.delete_prefix("rspec ") : ""
        description = "" if description.match?(/\A[ \t]*\n[ \t]*\n/)
        [target.delete_prefix("'").delete_suffix("'").delete_prefix("./"), description.split.join(" ")]
      end
      unless ids.size == failures && ids.all? { |target, description| target.match?(/\A[^\n]+(?:\[\d+(?::\d+)*\]|:\d+)\z/) && !description.to_s.empty? }
        raise InvalidReport, "RSpec failure list does not identify all #{failures} failures"
      end

      outcomes = ids.to_h { |target, description| ["#{target} # #{description}", "failure"] }
      errors = 0
    when "minitest"
      summaries = stdout.scan(MINITEST_SUMMARY)
      if summaries.all? { |summary| summary.first == "0" }
        test_unit = stdout.scan(TEST_UNIT_SUMMARY)
        if test_unit.any?
          tests, failures, errors = test_unit.transpose.map { |counts| counts.sum(&:to_i) }
          if tests.positive?
            raise InvalidReport, "Test::Unit reported #{tests} tests (#{failures} failed, #{errors} errored). The Minitest adapter cannot compare its outcomes"
          end
        end
      end
      raise InvalidReport, "expected one Minitest summary, found #{summaries.size}" unless summaries.one?

      count, assertions, failures, errors, skipped = summaries.first.map(&:to_i)
      details = stdout.scan(/^[ \t]*\d+\) (Failure|Error):\n([^\n]+#[^\n]+)$/)
      # Rails prints inline failures. Plur can emit both these and a numbered final report.
      # A test and its teardown can each raise. Rails counts the errored test once.
      details = stdout.scan(/^(Failure|Error):\n([^\n]+#[^\n]+)$/).uniq if details.empty?
      entries = details.map { |kind, id| [id.sub(/ \[.*:-?\d+\]:\z/, "").delete_suffix(":"), kind.downcase] }
      unless entries.count { |_, kind| kind == "failure" } == failures && entries.count { |_, kind| kind == "error" } == errors
        raise InvalidReport, "Minitest failure details do not identify all #{failures} failures and #{errors} errors"
      end

      outcomes = entries.to_h
    else
      raise ArgumentError, "unknown framework #{framework.inspect}"
    end

    raise InvalidReport, "zero tests reported" if count.zero?
    raise InvalidReport, "reported outcome counts exceed test count" if failures + errors + skipped > count
    raise InvalidReport, "duplicate failing test identifiers" unless outcomes.size == failures + errors
    unless status.zero? == outcomes.empty?
      raise InvalidReport, "exit status #{status} conflicts with reported failure outcomes"
    end

    {count: count, skipped: skipped, assertions: assertions, failures: failures, errors: errors,
     outcomes: outcomes, exit_status: status}
  end

  def self.compare(first, second, parallel)
    flaky = first[:outcomes].keys.union(second[:outcomes].keys).sort.filter_map do |id|
      observed = [first[:outcomes][id], second[:outcomes][id]].uniq
      [id, observed] if observed.size > 1
    end.to_h

    differences = []
    %i[count skipped].each do |key|
      if first[key] != second[key]
        return {status: "blocked", reason: "stock #{key} changed between runs", flaky: flaky}
      end
      differences << key if first[key] != parallel[key]
    end

    stock_assertions_agree = first[:assertions] == second[:assertions]
    observed_outcome_set = [first[:outcomes], second[:outcomes]].include?(parallel[:outcomes])
    if stock_assertions_agree && (flaky.empty? || observed_outcome_set) && first[:assertions] != parallel[:assertions]
      differences << :assertions
    end

    stable = first[:outcomes].reject { |id, _| flaky.key?(id) }
    actual = parallel[:outcomes].reject { |id, _| flaky.key?(id) }
    differences << :outcomes if stable != actual
    unexpected_flaky_outcomes = flaky.keys.reject { |id| flaky.fetch(id).include?(parallel[:outcomes][id]) }
    differences << :flaky_outcomes unless unexpected_flaky_outcomes.empty?

    if first[:outcomes].empty? == second[:outcomes].empty? && first[:exit_status] != second[:exit_status]
      return {status: "blocked", reason: "stock exit status changed without a pass/fail change", flaky: flaky}
    end

    stock_exits = [first, second].select { |run| run[:outcomes].empty? == parallel[:outcomes].empty? }
      .map { |run| run[:exit_status] }.uniq
    differences << :exit_status unless stock_exits.include?(parallel[:exit_status])

    if differences.empty? && flaky.empty? && !stock_assertions_agree
      return {status: "blocked", reason: "stock assertion totals changed between runs (#{first[:assertions]} and #{second[:assertions]})", flaky: flaky}
    end

    {status: differences.empty? ? "equal" : "different", differences: differences, flaky: flaky,
     unexpected_flaky_outcomes: unexpected_flaky_outcomes}
  end

  def self.capture(framework, label, command, chdir:, evidence_dir:, timeout:, env: {})
    argv = timeout ? ["timeout", "--kill-after=20s", timeout.to_s, *command] : command
    executable = argv.fetch(0)
    out = File.join(evidence_dir, "#{label}.stdout")
    err = File.join(evidence_dir, "#{label}.stderr")
    started = Process.clock_gettime(Process::CLOCK_MONOTONIC)
    pid = Process.spawn(env, [executable, executable], *argv.drop(1), chdir: chdir, out: out, err: err)
    _, status = Process.wait2(pid)
    stdout, stderr = [out, err].map { |file| File.binread(file).force_encoding("UTF-8").scrub }
    result = {command: command, exit_status: status.exitstatus, signal: status.termsig, seconds: (Process.clock_gettime(Process::CLOCK_MONOTONIC) - started).round(3)}
    begin
      result[:report] = parse(framework, stdout, stderr, status.exitstatus)
    rescue InvalidReport => error
      result[:reason] = error.message
    end
    result
  rescue Errno::ENOENT, Errno::EACCES => error
    {command: command, reason: error.message}
  end

  def self.run(framework, serial:, parallel:, chdir:, evidence_dir:, timeout: nil, replay: nil, stock_2_env: {})
    stock_commands = [serial, serial]
    if replay
      replay = CorpusRSpecReplay.new(framework, serial: serial, parallel: parallel, chdir: chdir, evidence_dir: evidence_dir, **replay)
      if replay.diagnostics[:reason]
        return {status: "blocked", reason: replay.diagnostics.fetch(:reason), replay: replay.diagnostics, runs: {}}
      end
      stock_commands = replay.stock_commands
      parallel = replay.parallel
    end
    commands = [
      ["stock-1", stock_commands.first, {}],
      ["stock-2", stock_commands.last, stock_2_env],
      ["plur", parallel, replay&.env || {}]
    ]
    results = commands.to_h do |label, command, env|
      [label, capture(framework, label, command, chdir: chdir, evidence_dir: evidence_dir, timeout: timeout, env: env)]
    end
    results.fetch("stock-2")[:env] = stock_2_env unless stock_2_env.empty?

    reports = results.values.map { |result| result[:report] }
    verdict = if reports.all?
      compare(*reports)
    else
      {status: "blocked", reason: results.filter_map { |label, result| "#{label}: #{result[:reason]}" if result[:reason] }.join("; ")}
    end

    verdict[:runs] = results
    if replay
      replay.finish(verdict, chdir: chdir, evidence_dir: evidence_dir, timeout: timeout)
      verdict[:replay] = replay.diagnostics
    end
    verdict
  end
end
