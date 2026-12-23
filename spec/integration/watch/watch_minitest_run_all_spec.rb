require "spec_helper"

RSpec.describe "plur watch with Minitest" do
  include PlurWatchHelper

  def with_minitest_watch_project
    with_fixture_copy(project_fixture!("minitest-outcomes")) do |project|
      test_dir = project.join("test/watch")
      test_dir.mkpath
      {"first" => "first_test.rb", "second" => "second test_test.rb", "excluded" => "excluded_test.rb"}.each do |name, file|
        test_dir.join(file).write(<<~RUBY)
          require "minitest/autorun"

          class #{name.capitalize}Test < Minitest::Test
            def test_runs
              assert #{name != "excluded"}
            end
          end
        RUBY
      end
      project.join(".plur.toml").write(<<~TOML)
        use = "unit"

        [job.unit]
        framework = "minitest"
        cmd = ["bundle", "exec", "ruby", "-Itest"]
        target_pattern = "test/watch/**/*_test.rb"
        exclude_patterns = ["test/watch/excluded_test.rb"]

        [[watch]]
        source = "test/watch/**/*_test.rb"
        jobs = ["unit"]
      TOML

      with_unbundled_env { yield project }
    end
  end

  it "runs all matching files on Enter and applies the job's excludes" do
    with_minitest_watch_project do |project|
      entered = false
      result = capture_plur_watch_process(dir: project, timeout: PlurWatchHelper::DEFAULT_PLUR_WATCH_TIMEOUT) do |process|
        if !entered && watch_ready?(process.err, process.ready_state, ready_dirs: :detected)
          process.stdin.puts("")
          entered = true
        elsif entered && !process.stdin.closed? && process.err.include?("Finished job")
          process.stdin.puts("exit")
          process.close_stdin
        end
      end

      expect(result).to be_success
      expect(result.out).to include("2 runs, 2 assertions, 0 failures, 0 errors"), result.out + result.err
      expect(result.out).to include("Exiting watch mode...")
    end
  end

  it "reports when no matching files are left after exclusions" do
    with_minitest_watch_project do |project|
      FileUtils.rm_f([project.join("test/watch/first_test.rb"), project.join("test/watch/second test_test.rb")])
      result = run_plur_watch_interactive(commands: ["", "exit"], dir: project)

      expect(result).to be_success
      expect(result.err).to include("no test files found for job")
      expect(result.out).not_to include("[plur] bundle exec ruby")
    end
  end
end
