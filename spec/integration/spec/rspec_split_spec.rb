require "spec_helper"

RSpec.describe "Plur --rspec-split (experimental)" do
  def runtime_cache_data
    runtime_files = Dir.glob(File.join(plur_home, "runtime", "*.json"))
    expect(runtime_files.size).to eq(1)
    [JSON.parse(File.read(runtime_files.first)), runtime_files.first]
  end

  it "preserves the cache and runs every example after a worker exits early" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("interrupted-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      File.write(File.join(project, "spec", "interrupted_spec.rb"), <<~RUBY)
        RSpec.configure { |config| config.order = :defined }

        RSpec.describe "Interrupted worker" do
          it("first") { expect(1 + 1).to eq(2) }
          it("second") { expect(2 + 2).to eq(4) }
          it "third" do
            exit! 1 if ENV["PLUR_TEST_EXIT_EARLY"] == "1"
            expect(3 + 3).to eq(6)
          end
          it("fourth") { expect(4 + 4).to eq(8) }
        end
      RUBY

      Dir.chdir(project) do
        warm_run = run_plur("-n", "1", "--color=never")
        expect(warm_run.out).to include("4 examples, 0 failures")
        cache, runtime_file = runtime_cache_data
        expect(cache.fetch("files").fetch("spec/interrupted_spec.rb").fetch("runtime_seconds")).to be > 0
        original_cache = File.binread(runtime_file)

        interrupted_run = run_plur_allowing_errors("-n", "1", "--color=never",
          env: {"PLUR_TEST_EXIT_EARLY" => "1"})
        expect(interrupted_run.exit_status).to eq(70)
        expect(interrupted_run.out).to include("2 examples, 0 failures")
        cache_after_interruption = File.binread(runtime_file)

        split_run = run_plur("--rspec-split", "-n", "2", "--color=never", "--debug")
        aggregate_failures do
          expect(cache_after_interruption).to eq(original_cache)
          expect(split_run.err).to include("rspec-split applied")
          expect(split_run.out).to include("4 examples, 0 failures")
        end
      end
    end
  end

  it "runs every example after an .rspec --fail-fast run stops partway through a file" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("fail-fast-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      File.write(File.join(project, ".rspec"), "--fail-fast\n--order defined\n")
      File.write(File.join(project, "spec", "fail_fast_spec.rb"), <<~RUBY)
        RSpec.describe "Fail fast" do
          it("first") { expect(1 + 1).to eq(2) }
          it("second") { expect(ENV["PLUR_TEST_FAIL"]).to be_nil }
          it("third") { expect(3 + 3).to eq(6) }
          it("fourth") { expect(4 + 4).to eq(8) }
        end
      RUBY

      Dir.chdir(project) do
        warm_run = run_plur("-n", "1", "--color=never")
        expect(warm_run.out).to include("4 examples, 0 failures")

        failed_run = run_plur_allowing_errors("-n", "1", "--color=never",
          env: {"PLUR_TEST_FAIL" => "1"})
        expect(failed_run.exit_status).to eq(1)
        expect(failed_run.out).to include("2 examples, 1 failure")

        split_run = run_plur("--rspec-split", "-n", "2", "--color=never", "--debug")
        aggregate_failures do
          expect(split_run.err).to include("rspec-split applied")
          expect(split_run.out).to include("4 examples, 0 failures")
        end
      end
    end
  end

  it "honors --tag inclusions and exclusions in a split file" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("tag-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      File.write(File.join(project, "spec", "slow_spec.rb"), <<~RUBY)
        RSpec.describe "Slow" do
          it("one", :slow) { sleep 0.1 }
          it("two") { sleep 0.1 }
          it("three") { sleep 0.1 }
          it("four", :slow) { sleep 0.1 }
          it("five") { sleep 0.1 }
          it("six") { sleep 0.1 }
        end
      RUBY
      File.write(File.join(project, "spec", "fast_spec.rb"), <<~RUBY)
        RSpec.describe("Fast") { it("passes") { expect(1).to eq(1) } }
      RUBY

      Dir.chdir(project) do
        run_plur("-n", "2")

        result = run_plur("--rspec-split", "-n", "2", "--tag", "slow", "--color=never", "--debug")
        aggregate_failures do
          expect(result.err).to include("rspec-split applied")
          expect(result.out).to include("2 examples, 0 failures")
        end

        excluded = run_plur("--rspec-split", "-n", "2", "--tag", "~slow", "--color=never", "--debug")
        aggregate_failures do
          expect(excluded.err).to include("rspec-split applied")
          expect(excluded.out).to include("5 examples, 0 failures")
        end
      end
    end
  end

  it "runs an example that exists only in the split run's environment" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("env-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      File.write(File.join(project, "spec", "slow_spec.rb"), <<~RUBY)
        RSpec.describe "Slow" do
          it("one") { sleep 0.1 }
          it("two") { sleep 0.1 }
          it("three") { sleep 0.1 }
          it("four") { sleep 0.1 }
          it("five") { sleep 0.1 }
          it("six") { sleep 0.1 }
          it("extra") { expect(ENV["EXTRA"]).to eq("1") } if ENV["EXTRA"]
        end
      RUBY
      File.write(File.join(project, "spec", "fast_spec.rb"), <<~RUBY)
        RSpec.describe("Fast") { it("passes") { expect(1).to eq(1) } }
      RUBY

      Dir.chdir(project) do
        expect(run_plur("-n", "2", "--color=never").out).to include("7 examples, 0 failures")

        result = run_plur("--rspec-split", "-n", "2", "--color=never", "--debug", env: {"EXTRA" => "1"})
        aggregate_failures do
          expect(result.err).to include("rspec-split applied")
          expect(result.out).to include("8 examples, 0 failures")
        end
      end
    end
  end

  it "does not split without recorded runtimes when every worker has files" do
    Dir.chdir(default_ruby_dir) do
      result = run_plur("--rspec-split", "--dry-run", "-n", "4")
      expect(result.err).to include("[dry-run] Worker 0:")
      expect(result.err).not_to include("PLUR_SPLIT")
    end
  end

  it "splits one file across idle workers without a recorded runtime" do
    Dir.chdir(default_ruby_dir) do
      dry_run = run_plur("--rspec-split", "--dry-run", "-n", "4", "spec/calculator_spec.rb")
      worker_lines = dry_run.err.lines.grep(/\[dry-run\] Worker/)
      expect(worker_lines.size).to eq(4)
      expect(worker_lines).to all(include("PLUR_SPLIT=", "spec/calculator_spec.rb"))

      plain = run_plur("-n", "1", "--color=never", "spec/calculator_spec.rb")
      split = run_plur("--rspec-split", "-n", "4", "--color=never", "spec/calculator_spec.rb")
      expect(split.out[/\d+ examples, 0 failures/]).to eq(plain.out[/\d+ examples, 0 failures/])
    end
  end

  it "gives every worker the whole long-running file and its own chunk" do
    Dir.chdir(default_ruby_dir) do
      run_plur("-n", "2")
      cache, runtime_file = runtime_cache_data
      cache["files"]["spec/calculator_spec.rb"]["runtime_seconds"] = 60.0
      File.write(runtime_file, JSON.pretty_generate(cache))

      result = run_plur("--rspec-split", "--dry-run", "-n", "4")
      worker_lines = result.err.lines.grep(/\[dry-run\] Worker/)
      splits = worker_lines.map { |line| JSON.parse(line[/PLUR_SPLIT='(.*?)'/, 1]).fetch("spec/calculator_spec.rb") }
      aggregate_failures do
        expect(worker_lines.size).to eq(4)
        expect(worker_lines).to all(include(" spec/calculator_spec.rb"))
        expect(result.err).not_to match(%r{calculator_spec\.rb:\d})
        expect(splits.map(&:first)).to eq([64] * 4)
        expect(splits.flat_map(&:last).sort).to eq((0...64).to_a)
      end
    end
  end

  it "balances chunks by the bucket seconds recorded when the file was split" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("balance-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      # The slow examples' scoped ids, 1:1 and 1:2, hash to buckets 54 and 12.
      # With every bucket weighing the same, even buckets share a chunk.
      File.write(File.join(project, "spec", "slow_spec.rb"), <<~RUBY)
        RSpec.describe "Slow" do
          12.times do |i|
            it("example \#{i}") { sleep 0.3 if i < 2 }
          end
        end
      RUBY
      File.write(File.join(project, "spec", "fast_spec.rb"), <<~RUBY)
        RSpec.describe("Fast") { it("passes") { expect(1).to eq(1) } }
      RUBY

      test_seconds = ->(result) { result.err.scan(/finished worker=\d+ .*tests=(\S+)/).flatten.map(&:to_f) }

      Dir.chdir(project) do
        run_plur("-n", "2")

        unweighted = run_plur("--rspec-split", "-n", "2", "--color=never", "--debug")
        aggregate_failures do
          expect(unweighted.out).to include("13 examples, 0 failures")
          expect(test_seconds.call(unweighted).max).to be >= 0.6
        end

        files = runtime_cache_data.first.fetch("files")
        aggregate_failures do
          expect(files.fetch("spec/slow_spec.rb").fetch("split_seconds").size).to eq(64)
          expect(files.fetch("spec/fast_spec.rb")).not_to have_key("split_seconds")
        end

        dry_run = run_plur("--rspec-split", "--dry-run", "--debug", "-n", "2")
        buckets = dry_run.err.scan(/PLUR_SPLIT='(.*?)'/).map { |(plan)| JSON.parse(plan).fetch("spec/slow_spec.rb").last }
        planned = dry_run.err.scan(/planned worker=\d+ files=\d+ seconds=(\S+)/).flatten.map(&:to_f)
        aggregate_failures do
          expect(buckets.flatten.sort).to eq((0...64).to_a)
          expect(buckets.map { |mine| mine & [12, 54] }).to contain_exactly([12], [54])
          expect(planned.size).to eq(2)
          expect(planned.min / planned.max).to be > 0.8
        end

        balanced = run_plur("--rspec-split", "-n", "2", "--color=never", "--debug")
        aggregate_failures do
          expect(balanced.out).to include("13 examples, 0 failures")
          expect(test_seconds.call(balanced)).to all(be >= 0.3)
        end
      end
    end
  end

  it "does not split when passthrough args select examples with -e" do
    Dir.chdir(default_ruby_dir) do
      run_plur("-n", "2", "spec/calculator_spec.rb")

      result = run_plur("--rspec-split", "--dry-run", "-n", "4", "spec/calculator_spec.rb", "--", "-e", "adds")
      expect(result.err).to include("[dry-run] Worker 0:")
      expect(result.err).not_to include("PLUR_SPLIT")
    end
  end

  it "runs generated examples that share a line exactly once" do
    Dir.chdir(project_fixture("rspec-success-simple")) do
      run_plur("-n", "2", "spec/generated_examples_spec.rb")

      result = run_plur("--rspec-split", "-n", "4", "--color=never", "--debug", "spec/generated_examples_spec.rb")
      aggregate_failures do
        expect(result.err).to include("rspec-split applied")
        expect(result.out).to include("8 examples, 0 failures")
      end
    end
  end

  it "splits shared examples with the spec that includes them", :pty do
    Dir.chdir(project_fixture("rspec-success-simple")) do
      raw_out, _raw_err, raw_status = Open3.capture3(
        "bundle", "exec", "rspec",
        "spec/shared_example_consumers_spec.rb",
        "--format", "progress",
        "--no-color"
      )
      expect(raw_status).to be_success
      expect(raw_out).to match(/\A\s*Randomized with seed \d+\n\.\.\.\.\./)
      expect(raw_out).to include("5 examples, 0 failures")
      expect(raw_out).not_to include("with a small sum")

      warm_run = run_in_pty(plur_binary, "-n", "2", "--color=never", "spec/shared_example_consumers_spec.rb", chdir: Dir.pwd)
      expect(warm_run.out).to match(/\A\.\.\.\.\./)
      expect(warm_run.out).to include("5 examples, 0 failures")
      expect(warm_run.out).not_to include("with a small sum")

      files = runtime_cache_data.first.fetch("files")
      expect(files).to include("spec/shared_example_consumers_spec.rb")
      expect(files).not_to include("spec/support/shared_examples/arithmetic_examples.rb")

      dry_run = run_plur("--rspec-split", "--dry-run", "-n", "4", "spec/shared_example_consumers_spec.rb")
      expect(dry_run.err.scan(%r{PLUR_SPLIT='\{"spec/shared_example_consumers_spec\.rb":\[64,}).size).to eq(4)

      result = run_in_pty(plur_binary, "--rspec-split", "-n", "4", "--color=never", "spec/shared_example_consumers_spec.rb", chdir: Dir.pwd)
      expect(result.exit_status).to eq(0)
      expect(result.out).to match(/^\.\.\.\.\./)
      expect(result.out).to include("5 examples, 0 failures")
      expect(result.out).not_to include("with a small sum")
    end
  end

  it "fails when workers define different examples in a split file" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("guard-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      File.write(File.join(project, "spec", "per_worker_spec.rb"), <<~RUBY)
        RSpec.describe "Per worker" do
          it("one") { expect(1).to eq(1) }
          it("two") { expect(2).to eq(2) }
          it("three") { expect(3).to eq(3) }
          it("only in worker 2") { expect(4).to eq(4) } if ENV["TEST_ENV_NUMBER"] == "2"
        end
      RUBY

      Dir.chdir(project) do
        run_plur("-n", "2")

        result = run_plur_allowing_errors("--rspec-split", "-n", "2", "--color=never")
        aggregate_failures do
          expect(result.exit_status).to eq(1)
          expect(result.err).to match(/workers loaded different examples from spec\/per_worker_spec\.rb: worker \d loaded [34] \(digest \h+\), worker \d loaded [34]/)
        end
      end
    end
  end

  it "fails when a split file's examples run more than once" do
    tmp_root = ROOT_PATH.join("tmp")
    FileUtils.mkdir_p(tmp_root)

    Dir.mktmpdir("duplicate-split-", tmp_root.to_s) do |project|
      FileUtils.mkdir_p(File.join(project, "spec"))
      # Replacing the exclusion filter also removes plur's split filter.
      File.write(File.join(project, "spec", "replaced_filter_spec.rb"), <<~RUBY)
        RSpec.configure { |config| config.exclusion_filter = {skip_me: true} }

        RSpec.describe "Replaced filter" do
          it("one") { expect(1).to eq(1) }
          it("two") { expect(2).to eq(2) }
        end
      RUBY

      Dir.chdir(project) do
        run_plur("-n", "2")

        result = run_plur_allowing_errors("--rspec-split", "-n", "2", "--color=never")
        aggregate_failures do
          expect(result.exit_status).to eq(1)
          expect(result.err).to match(/example \.\/spec\/replaced_filter_spec\.rb\[1:\d\] ran more than once/)
        end
      end
    end
  end
end
