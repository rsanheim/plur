require "spec_helper"
require "open3"

RSpec.describe "plur watch reload", :skip_if_ci do
  it "re-enters startup through the same path when reload is requested with relative -C" do
    Dir.mktmpdir do |tmpdir|
      project_dir = File.join(tmpdir, "project")
      FileUtils.mkdir_p(File.join(project_dir, "spec"))

      File.write(File.join(project_dir, "spec", "example_spec.rb"), <<~RUBY)
        RSpec.describe "Example" do
          it "passes" do
            expect(true).to be true
          end
        end
      RUBY

      File.write(File.join(project_dir, "Gemfile"), "source 'https://rubygems.org'\ngem 'rspec'\n")
      File.write(File.join(project_dir, ".plur.toml"), <<~TOML)
        use = "rspec"

        [job.rspec]
        cmd = ["bin/rspec"]
        target_pattern = "spec/**/*_spec.rb"
      TOML

      output, status = Open3.capture2e(
        plur_binary, "-C", "project", "watch", "run", "--timeout", "1",
        chdir: tmpdir, stdin_data: "reload\n"
      )

      expect(status).to be_success, output
      expect(output.scan("ready and watching").size).to eq(2)
    end
  end
end
