require "spec_helper"
require_relative "../../benchmarks/corpus-parity"

RSpec.describe CorpusParity do
  def rspec(failures: [], count: 3, pending: 0, exit_status: failures.empty? ? 0 : 1)
    stdout = "\e[31m#{count} examples, #{failures.size} failures, #{pending} pending\e[0m\n"
    if failures.any?
      stdout += "\nFailed examples:\n\n"
      stdout += failures.map { |id| "rspec #{id} # a failing example\n" }.join
    end
    described_class.parse("rspec", stdout, "", exit_status)
  end

  def minitest(failure:, error:)
    stdout = <<~OUTPUT
      Finished in 0.0123s
        1) Error:
      Namespaced::Suite##{error}:
      RuntimeError: raised

        2) Failure:
      Namespaced::Suite##{failure} [test/suite.rb:92]:
      Expected true to be false.

      9 runs, 8 assertions, 1 failure, 1 error, 1 skip
    OUTPUT
    described_class.parse("minitest", stdout, "", 1)
  end

  def minitest_assertions(assertions, failures: [], skips: 0)
    details = failures.each_with_index.map { |name, i| "#{i + 1}) Failure:\nSuite##{name}\n" }.join
    summary = "4 runs, #{assertions} assertions, #{failures.size} failures, 0 errors, #{skips} skips\n"
    described_class.parse("minitest", details + summary, "", failures.empty? ? 0 : 1)
  end

  it "matches genuine failures despite ordering and dot prefixes" do
    first = rspec(failures: ["./spec/a_spec.rb:17", "./spec/b_spec.rb:42"])
    second = rspec(failures: ["spec/b_spec.rb:42", "spec/a_spec.rb:17"])
    expect(described_class.compare(first, second, second)[:status]).to eq("equal")
  end

  it "notices a different failure even when failure count and exit status agree" do
    stock = minitest(failure: "test_adds", error: "test_removes")
    parallel = minitest(failure: "test_removes", error: "test_adds")
    expect(described_class.compare(stock, stock, parallel)).to include(status: "different", differences: [:outcomes])
  end

  it "blocks unstable stock assertion totals with identical outcomes" do
    first = minitest_assertions(6, failures: ["test_fixed"])
    second = minitest_assertions(8, failures: ["test_fixed"])
    parallel = minitest_assertions(7, failures: ["test_fixed"])
    expect(described_class.compare(first, second, parallel)).to include(status: "blocked",
      reason: "stock assertion totals changed between runs (6 and 8)")
  end

  it "preserves a skip count difference when stock assertion totals are unstable" do
    first = minitest_assertions(6)
    second = minitest_assertions(8)
    parallel = minitest_assertions(7, skips: 1)
    expect(described_class.compare(first, second, parallel)).to include(status: "different", differences: [:skipped])
  end

  it "compares stable assertion totals when Plur matches a complete stock outcome set" do
    first = minitest_assertions(8, failures: ["test_a"])
    second = minitest_assertions(8, failures: ["test_b"])
    parallel = minitest_assertions(9, failures: ["test_a"])
    expect(described_class.compare(first, second, parallel)).to include(status: "different", differences: [:assertions])
  end

  it "does not compare assertion totals for a new combination of observed flaky outcomes" do
    first = minitest_assertions(8, failures: ["test_a"])
    second = minitest_assertions(8, failures: ["test_b"])
    parallel = minitest_assertions(9, failures: %w[test_a test_b])
    expect(described_class.compare(first, second, parallel)).to include(status: "equal", differences: [])
  end

  it "compares Rails inline results with Plur's numbered Minitest report" do
    details = <<~OUTPUT
      Failure:
      ZoneTest#test_offset [test/zone_test.rb:42]:
      Expected local offset

      Error:
      ZoneTest#test_lookup:
      ArgumentError: invalid zone
    OUTPUT
    summary = "5 runs, 4 assertions, 1 failure, 1 error, 0 skips\n"
    stock = described_class.parse("minitest", details + summary, "", 1)
    numbered = details.sub("Failure:", "  1) Failure:").sub("Error:", "  2) Error:")
    parallel = described_class.parse("minitest", details + numbered + summary, "", 1)
    expect(stock[:outcomes]).to eq("ZoneTest#test_offset" => "failure", "ZoneTest#test_lookup" => "error")
    expect(described_class.compare(stock, stock, parallel)[:status]).to eq("equal")
  end

  it "counts Rails errors by test when both setup and teardown raise" do
    stdout = <<~OUTPUT
      Error:
      SearchTest#test_index:
      Connection refused in setup
      Error:
      SearchTest#test_index:
      Cannot close connection in teardown
      1 run, 0 assertions, 0 failures, 1 error, 0 skips
    OUTPUT
    expect(described_class.parse("minitest", stdout, "", 1)[:outcomes]).to eq("SearchTest#test_index" => "error")
    expect { described_class.parse("minitest", stdout.sub("1 error", "2 errors"), "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /do not identify/)
  end

  it "lists flaky failures and still compares stable failure IDs" do
    stable = rspec(failures: ["./spec/a_spec.rb:17"])
    flaky = rspec(failures: ["./spec/a_spec.rb:17", "'./spec/b_spec.rb[1:2]'"])
    expect(described_class.compare(stable, flaky, stable)).to include(status: "equal",
      flaky: {"spec/b_spec.rb[1:2] # a failing example" => [nil, "failure"]})
    expect(described_class.compare(stable, flaky, rspec)[:status]).to eq("different")
  end

  it "expects the exact observed exit status for a flaky pass or failure" do
    passing = rspec
    failing = rspec(failures: ["spec/a_spec.rb:17"], exit_status: 2)
    expect(described_class.compare(passing, failing, failing)[:status]).to eq("equal")
    differences = described_class.compare(passing, failing, rspec(failures: ["spec/a_spec.rb:17"]))[:differences]
    expect(differences).to eq([:exit_status])
  end

  it "blocks stock count drift that cannot be attributed to a failed example" do
    expect(described_class.compare(rspec(count: 3), rspec(count: 2), rspec(count: 2))).to include(status: "blocked")
  end

  it "applies and records only the declared second-stock overrides" do
    ENV["POSTGRES_DATABASE"] = "stock"
    ENV["AMBIENT_FIXTURE"] = "not a declared override"
    command = [RbConfig.ruby, "-rjson", "-e", <<~RUBY]
      puts JSON.generate(ENV.values_at("POSTGRES_DATABASE", "TEST_ENV_NUMBER", "AMBIENT_FIXTURE"))
      puts "3 examples, 0 failures"
    RUBY
    Dir.mktmpdir("corpus-stock-env-", ROOT_PATH.join("tmp")) do |dir|
      result = described_class.run("rspec", serial: command, parallel: command,
        chdir: dir, evidence_dir: dir, stock_2_env: {"POSTGRES_DATABASE" => "stock2"})
      expect(result.fetch(:status)).to eq("equal")
      result.fetch(:runs).each do |label, run|
        database = (label == "stock-2") ? "stock2" : "stock"
        expect(JSON.parse(File.foreach(File.join(dir, "#{label}.stdout")).first)).to eq([database, nil, "not a declared override"])
        if label == "stock-2"
          expect(run.fetch(:env)).to eq("POSTGRES_DATABASE" => "stock2")
        else
          expect(run).not_to have_key(:env)
        end
      end
    end
  end

  it "inherits the same environment for all commands when no stock override is configured" do
    ENV["POSTGRES_DATABASE"] = "stock"
    command = [RbConfig.ruby, "-e", 'puts ENV.fetch("POSTGRES_DATABASE"); puts "3 examples, 0 failures"']
    Dir.mktmpdir("corpus-stock-env-", ROOT_PATH.join("tmp")) do |dir|
      result = described_class.run("rspec", serial: command, parallel: command,
        chdir: dir, evidence_dir: dir)
      expect(result.fetch(:status)).to eq("equal")
      result.fetch(:runs).each do |label, run|
        expect(File.foreach(File.join(dir, "#{label}.stdout")).first).to eq("stock\n")
        expect(run).not_to have_key(:env)
      end
    end
  end

  it "blocks an invalid seeded comparison before invoking the commands" do
    Dir.mktmpdir("corpus-seed-", ROOT_PATH.join("tmp")) do |dir|
      result = described_class.run("rspec", serial: %w[bundle exec rspec], parallel: ["plur"],
        chdir: dir, evidence_dir: dir, replay: {seeds: [1, 1], workers: 2})
      expect(result).to include(status: "blocked", reason: /two distinct/, runs: {})
      expect(Dir.children(dir)).to be_empty
    end
  end

  it "matches multiline RSpec failures through scope and trailing summary or seed output" do
    list = <<~OUTPUT
      Failed examples:

      rspec ./spec/spec_a.rb:3 #\s
        As a visitor
        I want to use the site
       edits an item
      rspec './spec/spec_b.rb[1:2:1]' # normal examples

        As an admin
       manages things

    OUTPUT
    stock = described_class.parse("rspec", "4 examples, 2 failures\n\n" + list + "Randomized with seed 7213\n", "", 1)
    parallel = described_class.parse("rspec", list + "4 examples, 2 failures\n", "", 1)
    expect(stock.fetch(:outcomes)).to eq(
      "spec/spec_a.rb:3 # As a visitor I want to use the site edits an item" => "failure",
      "spec/spec_b.rb[1:2:1] # normal examples As an admin manages things" => "failure"
    )
    expect(described_class.compare(stock, stock, parallel).fetch(:status)).to eq("equal")
  end

  it "keeps coverage tool footers out of RSpec failure descriptions" do
    stdout = "2 examples, 1 failure\n\nFailed examples:\n\nrspec ./spec/spec_a.rb:3 # As a visitor\n\n"
    ["Coverage report generated for RSpec to /path with 12 lines",
      "Stopped processing SimpleCov as a previous error was detected"].each do |footer|
      report = described_class.parse("rspec", stdout + footer + "\n", "", 1)
      expect(report.fetch(:outcomes)).to eq("spec/spec_a.rb:3 # As a visitor" => "failure")
    end
  end

  it "rejects an ambiguous trailing block and does not treat it as a missing description" do
    stdout = "2 examples, 1 failure\n\nFailed examples:\n\nrspec ./spec/spec_a.rb:3 # "
    expect { described_class.parse("rspec", stdout + "As a visitor\n\nArbitrary tooling output\n", "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /ambiguous text/)
    expect { described_class.parse("rspec", stdout + "\n\n  Arbitrary tooling output\n", "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /does not identify all/)
  end

  it "rejects duplicate or truncated multiline failure records and timed-out runs" do
    failure = "rspec ./spec/spec_a.rb:3 # \n  As a visitor\n  edits an item\n"
    summary = "4 examples, 2 failures\n\nFailed examples:\n\n"
    expect { described_class.parse("rspec", summary + failure + failure, "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /duplicate failing/)
    expect { described_class.parse("rspec", summary + failure + "rspec ./spec/spec_b.rb:4 # \n", "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /does not identify all 2 failures/)
    expect { described_class.parse("rspec", summary + failure + failure, "", 124) }
      .to raise_error(CorpusParity::InvalidReport, /did not complete normally/)
  end

  it "rejects partial worker completion, empty runs, and ambiguous failure reports" do
    expect { described_class.parse("rspec", "3 examples, 0 failures\n", "worker 2 exited without an RSpec completion report", 0) }
      .to raise_error(CorpusParity::InvalidReport, /did not complete/)
    expect { rspec(count: 0) }.to raise_error(CorpusParity::InvalidReport, /zero tests/)
    expect { described_class.parse("minitest", "4 runs, 3 assertions, 1 failure, 0 errors, 0 skips\n", "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /do not identify/)
    expect { rspec(failures: ["spec/a_spec.rb:17", "spec/a_spec.rb:17"]) }
      .to raise_error(CorpusParity::InvalidReport, /duplicate failing/)
  end

  it "reports substantive Test::Unit results alongside an empty Minitest summary" do
    stdout = <<~OUTPUT
      4 tests, 6 assertions, 0 failures, 1 error, 0 pendings, 0 omissions, 0 notifications
      5 tests, 12 assertions, 1 failure, 2 errors, 0 pendings, 0 omissions, 0 notifications
      0 runs, 0 assertions, 0 failures, 0 errors, 0 skips
    OUTPUT
    expect { described_class.parse("minitest", stdout, "", 1) }
      .to raise_error(CorpusParity::InvalidReport, /Test::Unit reported 9 tests \(1 failed, 3 errored\).*cannot compare/)
  end
end
