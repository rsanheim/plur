# frozen_string_literal: true

require "json"
require "shellwords"

class CorpusRSpecReplay
  REPORT_KEYS = %i[count skipped failures errors outcomes exit_status].freeze

  attr_reader :stock_commands, :parallel, :env, :diagnostics

  def initialize(framework, serial:, parallel:, chdir:, evidence_dir:, seeds:, workers:)
    @stock_commands = [serial, serial]
    @parallel = parallel.dup
    @env = {}
    @diagnostics = {seeds: seeds}

    unless framework == "rspec" && serial.first(3) == %w[bundle exec rspec] &&
        ENV["PLUR_CONFIG_FILE"].to_s.empty? && !File.exist?(File.join(chdir, ".plur.toml")) &&
        !File.exist?(File.expand_path("~/.plur.toml"))
      @diagnostics = {seeds: seeds, status: "unavailable", reason: "replay requires stock bundle exec rspec and the default Plur RSpec job"}
      return
    end

    unless seeds.is_a?(Array) && seeds.size == 2 && seeds.all? { |seed| seed.is_a?(Integer) && seed >= 0 } && seeds.uniq.size == 2
      raise ArgumentError, "replay requires two distinct nonnegative integer seeds"
    end

    @seed = seeds.first
    @workers = Integer(workers)
    @receipts = File.join(evidence_dir, "worker-receipts")
    Dir.mkdir(@receipts)
    require_probe = ["--require", File.join(__dir__, "corpus-rspec-receipt.rb")].shelljoin
    @env = {
      "SPEC_OPTS" => [ENV["SPEC_OPTS"], require_probe].compact.join(" "),
      "CORPUS_REPLAY_RECEIPTS" => @receipts
    }
    @stock_commands = seeds.map { |seed| [*serial, "--seed", seed.to_s] }
    @parallel << "--" unless @parallel.include?("--")
    @parallel.concat(["--seed", @seed.to_s])
  rescue ArgumentError, SystemCallError => error
    @diagnostics.merge!(status: "unavailable", reason: error.message)
  end

  def finish(verdict, chdir:, evidence_dir:, timeout:)
    return if diagnostics[:status]

    differences = verdict.fetch(:differences, [])
    if verdict[:status] == "equal"
      diagnostics[:status] = "not-needed"
      return
    end
    unless differences.intersect?(%i[outcomes flaky_outcomes]) &&
        (differences - %i[outcomes flaky_outcomes exit_status]).empty?
      diagnostics.merge!(status: "unavailable", reason: "replay requires a failure-set disagreement without count or skip drift")
      return
    end

    entries = Dir[File.join(@receipts, "*.json")].map { |path| JSON.parse(File.read(path)) }
    entries.sort_by! { |entry| entry.fetch("roles").fetch("TEST_ENV_NUMBER").to_i }
    groups = (1..@workers).map(&:to_s)
    roles = entries.map { |entry| entry.fetch("roles") }
    expected_roles = groups.map { |group| {"PARALLEL_TEST_GROUPS" => @workers.to_s, "TEST_ENV_NUMBER" => group} }
    unless roles == expected_roles
      raise "missing or unexpected worker roles (expected #{groups.join(", ")})"
    end

    runs = diagnostics[:runs] = {}
    entries.each do |entry|
      raise "worker used a different seed" unless entry.fetch("seed") == @seed

      argv = entry.fetch("argv")
      unless argv.each_cons(2).any? { |option, value| option == "--seed" && value == @seed.to_s }
        raise "worker arguments did not carry the effective seed"
      end
      formatter = argv.each_cons(4).find_index do |require_flag, _, format_flag, name|
        require_flag == "-r" && format_flag == "--format" && name == "Plur::JsonRowsFormatter"
      end
      raise "unrecognized worker formatter arguments" unless formatter
      argv.slice!(formatter, 4)

      role = entry.fetch("roles")
      label = "replay-worker-#{role.fetch("TEST_ENV_NUMBER")}"
      runs[label] = CorpusParity.capture("rspec", label, ["bundle", "exec", "rspec", *argv],
        chdir: chdir, evidence_dir: evidence_dir, timeout: timeout, env: env.merge(role))
    end

    reports = runs.values.map { |run| run[:report] }
    unless reports.all?
      raise runs.filter_map { |label, run| "#{label}: #{run[:reason]}" if run[:reason] }.join("; ")
    end
    totals = %i[count skipped failures errors].to_h { |key| [key, reports.sum { |report| report.fetch(key) }] }
    outcomes = reports.flat_map { |report| report.fetch(:outcomes).to_a }.to_h
    raise "duplicate worker failure IDs" unless outcomes.size == totals.fetch(:failures)

    actual = totals.merge(outcomes: outcomes, exit_status: reports.map { |report| report.fetch(:exit_status) }.max)
    expected = verdict.fetch(:runs).fetch("plur").fetch(:report).slice(*REPORT_KEYS)
    diagnostics[:report] = actual
    mismatches = REPORT_KEYS.reject { |key| actual.fetch(key) == expected.fetch(key) }
    if mismatches.empty?
      diagnostics[:status] = "reproduced"
      verdict[:status] = "app-order-dependent"
    else
      diagnostics.merge!(status: "different", differences: mismatches)
    end
  rescue RuntimeError, KeyError, ArgumentError, SystemCallError, JSON::ParserError => error
    diagnostics.merge!(status: "unavailable", reason: error.message)
  end
end
