require "spec_helper"
require_relative "../../../benchmarks/corpus-parity"

RSpec.describe "Corpus parity with project runners" do
  it "recognizes the same failing examples and notices when plur runs a smaller suite" do
    with_fixture_copy(project_fixture!("failing_specs")) do |project|
      with_unbundled_env do
        system("bundle", "check", chdir: project, out: File::NULL, err: File::NULL) ||
          system("bundle", "install", chdir: project, out: File::NULL, exception: true)
        serial = %w[bundle exec rspec]
        parallel = [plur_binary, "-n", "2", "--color=never"]
        verdict = CorpusParity.run("rspec", serial: serial, parallel: parallel, chdir: project, evidence_dir: project)
        expect(verdict[:status]).to eq("equal"), verdict.inspect
        expect(verdict.dig(:runs, "stock-1", :report, :failures)).to be_positive
        subset = Dir.glob("spec/**/*_spec.rb", base: project).first
        verdict = CorpusParity.run("rspec", serial: serial, parallel: [*parallel, subset], chdir: project, evidence_dir: project)
        expect(verdict[:status]).to eq("different"), verdict.inspect
      end
    end
  end

  it "compares Minitest failures and errors by test name" do
    with_fixture_copy(project_fixture!("minitest-failures")) do |project|
      with_unbundled_env do
        system("bundle", "check", chdir: project, out: File::NULL, err: File::NULL) ||
          system("bundle", "install", chdir: project, out: File::NULL, exception: true)
        files = Dir.glob("test/**/*_test.rb", base: project)
        serial = ["bundle", "exec", "ruby", "-Itest", "-e", "ARGV.each { |file| require File.expand_path(file) }", *files]
        verdict = CorpusParity.run("minitest", serial: serial, parallel: [plur_binary, "-n", "2", "--color=never"], chdir: project, evidence_dir: project)
        expect(verdict[:status]).to eq("equal"), verdict.inspect
        expect(verdict.dig(:runs, "stock-1", :report, :failures)).to be_positive
      end
    end
  end
end
