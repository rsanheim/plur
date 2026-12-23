require "spec_helper"

RSpec.describe "RSpec rerun commands" do
  it "matches stock rspec when failing examples share a line" do
    Dir.mktmpdir("rspec-rerun-ids-", ROOT_PATH.join("tmp")) do |dir|
      FileUtils.mkdir_p(File.join(dir, "spec"))
      File.write(File.join(dir, "spec/repeated_spec.rb"), <<~RUBY)
        RSpec.describe "Repeated" do
          2.times { |i| it("fails only the first time") { raise "boom" if i.zero? } }
        end
      RUBY
      File.write(File.join(dir, "spec/other_spec.rb"), <<~RUBY)
        RSpec.describe("Other") { it("passes") {} }
      RUBY

      stock, _ = Open3.capture2("bundle", "exec", "rspec", "--no-color", chdir: dir)
      result = Dir.chdir(dir) { run_plur("-n", "2", "--color=never", allow_error: true) }

      stock_reruns = stock.lines.grep(/^rspec /)
      expect(stock_reruns).to contain_exactly(a_string_including("repeated_spec.rb[1:1]"))
      live, _, results = result.out.partition("Failures:")
      expect(live.lines.grep(/^rspec /)).to eq(stock_reruns)
      expect(results.lines.grep(/^rspec /)).to eq(stock_reruns)
    end
  end
end
