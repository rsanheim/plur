require "spec_helper"

RSpec.describe "command line" do
  describe "flags between operands" do
    it "runs every spec path around a flag" do
      result = run_plur("-C", default_ruby_dir, "--dry-run", "spec/calculator_spec.rb", "-n", "2", "spec/counter_spec.rb")

      expect(result.err).to include("[dry-run] Running 2 specs [rspec] in parallel using 2 workers")
      expect(result.err).to include("spec/calculator_spec.rb")
      expect(result.err).to include("spec/counter_spec.rb")
    end

    it "passes every rails task around a flag, in order" do
      result = run_plur("-C", default_rails_dir, "--dry-run", "rails", "db:migrate", "-n", "3", "db:seed")

      expect(result.err).to include("[dry-run] Worker 2:")
      expect(result.err).to include("bin/rails db:migrate db:seed")
    end

    it "takes --debug after the flags of watch run" do
      result = run_plur("-C", default_ruby_dir, "watch", "run", "--timeout", "1", "--debug")

      expect(result.err).to include("DEBUG - plur in timeout mode - with auto exit after 1 seconds")
    end
  end

  describe "values attached to a short flag" do
    it "takes -n4 and -n=4" do
      expect(run_plur("-C", default_ruby_dir, "--dry-run", "-n4").err).to include("using 4 workers")
      expect(run_plur("-C", default_ruby_dir, "--dry-run", "-n=4").err).to include("using 4 workers")
    end

    it "loads the config of the directory in -Cdir" do
      Dir.mktmpdir do |dir|
        FileUtils.mkdir_p(File.join(dir, "sub"))
        File.write(File.join(dir, ".plur.toml"), "workers = 7")
        File.write(File.join(dir, "sub", ".plur.toml"), "workers = 3")

        Dir.chdir(dir) do
          expect(run_plur("-Csub", "doctor").out).to match(/Workers:\s+3$/)
        end
      end
    end
  end

  describe "comma-separated lists" do
    it "drops an empty tag" do
      Dir.chdir(project_fixture!("rspec-success-simple")) do
        result = run_plur("-n", "2", "--tag", "")

        expect(result.out).to include("14 examples, 0 failures")
      end
    end

    it "keeps the backslashes of a glob" do
      Dir.mktmpdir do |dir|
        FileUtils.mkdir_p(File.join(dir, "spec", "[id]"))
        File.write(File.join(dir, "spec", "a_spec.rb"), "")
        File.write(File.join(dir, "spec", "[id]", "b_spec.rb"), "")

        result = run_plur("-C", dir, "--dry-run", "--exclude-pattern", 'spec/\[id\]/**')

        expect(result.err).to include("[dry-run] Running 1 spec [rspec]")
      end
    end

    it "keeps the default watch ignores for an empty --ignore" do
      result = run_plur_allowing_errors("watch", "find", ".git/foo.rb", "--ignore", "")

      expect(result.out).to include("msg=ignored file=.git/foo.rb")
    end
  end

  it "rejects a job key that is not a table" do
    Dir.mktmpdir do |dir|
      File.write(File.join(dir, ".plur.toml"), 'job = "minitest"')

      result = run_plur_allowing_errors("-C", dir, "--dry-run")

      expect(result.exit_status).to eq(1)
      expect(result.err).to include('Configuration error: .plur.toml: "job" must be a table, such as [job.rspec]')
    end
  end

  describe "usage errors" do
    it "exits 80 and points at help for an unknown flag" do
      result = run_plur_allowing_errors("--bogus")

      expect(result.exit_status).to eq(80)
      expect(result.out).to be_empty
      expect(result.err).to eq(<<~ERR)
        plur: error: unknown flag --bogus
        Run "plur --help" for usage.
      ERR
    end

    it "suggests the flag that was probably meant" do
      result = run_plur_allowing_errors("--wrokers", "3")

      expect(result.exit_status).to eq(80)
      expect(result.err).to include('unknown flag --wrokers, did you mean "--workers"?')
    end

    it "suggests the command that was probably meant" do
      result = run_plur_allowing_errors("watch", "fnd")

      expect(result.exit_status).to eq(80)
      expect(result.err).to include('unknown command "fnd" for "plur watch", did you mean "find"?')
      expect(result.err).to include('Run "plur watch --help" for usage.')
    end

    it "rejects a flag of another command on either side of the command" do
      [["doctor", "--tag", "x"], ["--tag", "x", "doctor"]].each do |args|
        result = run_plur_allowing_errors(*args)

        expect(result.exit_status).to eq(80)
        expect(result.err).to include('--tag is a flag of "plur spec", not "plur doctor"')
      end
    end

    it "does not take the next flag as a value" do
      result = run_plur_allowing_errors("-C", default_ruby_dir, "--tag", "--dry-run")

      expect(result.exit_status).to eq(80)
      expect(result.err).to include('--tag needs a value, but got "--dry-run"')
    end

    it "rejects passthrough args for a command that would ignore them" do
      [["rails:init", "--", "--trace"], ["doctor", "--", "x"]].each do |args|
        result = run_plur_allowing_errors(*args)

        expect(result.exit_status).to eq(80)
        expect(result.err).to include("passthrough args via -- are only supported for the spec, rails, and rake commands")
      end
    end

    it "rejects a command that help does not know" do
      result = run_plur_allowing_errors("help", "watch", "bogus")

      expect(result.exit_status).to eq(80)
      expect(result.out).to be_empty
      expect(result.err).to include('unknown command "bogus" for "plur watch"')
    end

    it "rejects config without a command" do
      result = run_plur_allowing_errors("config")

      expect(result.exit_status).to eq(80)
      expect(result.err).to include("expected a command: init")
    end
  end

  it "prints the same version line for --version and version, without a newline" do
    result = run_plur("--version")

    expect(result.out).to match(/\Aplur version=\S+\z/)
    expect(run_plur("version").out).to eq(result.out)
  end

  it "prints the version with a broken config file" do
    Dir.mktmpdir do |dir|
      File.write(File.join(dir, ".plur.toml"), "workers = ")

      Dir.chdir(dir) do
        expect(run_plur("version").out).to eq(run_plur("--version").out)
      end
    end
  end

  it "applies verbose and rspec-split from a config file to plur and plur spec" do
    Dir.mktmpdir do |dir|
      FileUtils.mkdir_p(File.join(dir, "spec"))
      File.write(File.join(dir, "spec", "a_spec.rb"), "")
      File.write(File.join(dir, ".plur.toml"), "verbose = true\nrspec-split = true\n")

      [[], ["spec"]].each do |command|
        result = run_plur("-C", dir, *command, "--dry-run")

        expect(result.err).to include("INFO  - job inherited defaults")
        expect(result.err).to include("[rspec, split]")
      end
    end
  end
end
