require "spec_helper"

RSpec.describe "RSpec failure IDs" do
  it "prints stock rerun arguments when examples share a location" do
    Dir.mktmpdir("rspec-failure-ids-", ROOT_PATH.join("tmp")) do |dir|
      FileUtils.mkdir_p(File.join(dir, "spec"))
      File.write(File.join(dir, "spec/repeated_spec.rb"), <<~RUBY_SPEC)
        RSpec.describe "Repeated examples" do
          2.times { it("has the same description") { raise "failure" } }
          2.times { |i| it("can pass at the same location") { raise "failure" if i.zero? } }
          it("has its own location") { raise "failure" }
        end
      RUBY_SPEC
      File.write(File.join(dir, "spec/passing_spec.rb"), 'RSpec.describe("Other") { it("passes") {} }')

      env = {"SHELL" => "/bin/zsh"}
      stock, _, status = Open3.capture3(env, "bundle", "exec", "rspec", "--no-color", chdir: dir)
      result = Dir.chdir(dir) { run_plur("-n", "2", "--color=never", allow_error: true, env: env) }
      expect(status.exitstatus).to eq(1)
      expect(result.exit_status).to eq(1)
      expect(result.err).to include("using 2 workers")

      stock_commands = stock.lines.grep(/^rspec /).sort
      expect(stock_commands.size).to eq(4)
      expect(stock_commands.count { |line| line.include?("]") }).to eq(3)
      expect(result.out.lines.grep(/^rspec /).sort).to eq(stock_commands)
    end
  end
end
