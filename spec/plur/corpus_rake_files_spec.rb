require "spec_helper"
require "json"

RSpec.describe "Corpus Rake file selection" do
  it "resolves the native task's explicit file list in stock order" do
    helper = ROOT_PATH.join("benchmarks/corpus-rake-files.rb")
    Dir.mktmpdir("corpus-rake-", ROOT_PATH.join("tmp")) do |dir|
      files = %w[z_test.rb a_test.rb]
      (files + ["other_test.rb"]).each { |file| File.write(File.join(dir, file), "puts #{file.inspect}\n") }
      File.write(File.join(dir, "Rakefile"), <<~RUBY)
        require "rake/testtask"
        task(:env) { abort "resolver must not invoke prerequisites" if ENV["RESOLVING"] }
        Rake::TestTask.new("test:adapter" => :env) { |t| t.test_files = #{files.inspect} }
      RUBY
      stdout, stderr, status = Open3.capture3({"TEST" => nil, "RESOLVING" => "1"}, RbConfig.ruby, helper.to_s,
        "test:adapter", chdir: dir)
      expect(status).to be_success, stderr
      expect(JSON.parse(stdout.delete_prefix("rake-files: "))).to eq(files)

      stdout, stderr, status = Open3.capture3({"TEST" => nil}, RbConfig.ruby, Gem.bin_path("rake", "rake"), "test:adapter", chdir: dir)
      expect(status).to be_success, stderr
      expect(stdout.lines(chomp: true)).to eq(files)
    end
  end
end
