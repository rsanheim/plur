require "spec_helper"
require_relative "../../../benchmarks/corpus-parity"

RSpec.describe "Corpus RSpec disagreement replay" do
  def run_fixture(assertion, workers: 4)
    fixture_root = File.expand_path("../../../tmp", __dir__)
    FileUtils.mkdir_p(fixture_root)
    Dir.mktmpdir("corpus-replay-", fixture_root) do |dir|
      FileUtils.mkdir_p(File.join(dir, "spec"))
      File.write(File.join(dir, "spec/state_spec.rb"), <<~RUBY)
        RSpec.describe "process-local setup" do
          before(:context) { $corpus_replay_state = :ready }
          it("sets state") { expect($corpus_replay_state).to eq(:ready) }
        end
      RUBY
      File.write(File.join(dir, "spec/dependent_spec.rb"), <<~RUBY)
        RSpec.describe "state from another file" do
          it("uses that state") { #{assertion} }
        end
      RUBY

      extra_files = %w[spec/extra_1_spec.rb spec/extra_2_spec.rb]
      extra_files.each do |path|
        File.write(File.join(dir, path), <<~RUBY)
          RSpec.describe "extra spec" do
            it("passes") { expect(true).to be(true) }
          end
        RUBY
      end

      result = CorpusParity.run("rspec",
        serial: ["bundle", "exec", "rspec", "spec/state_spec.rb", "spec/dependent_spec.rb", *extra_files],
        parallel: [plur_binary, "--first-is-1", "-n", "4"],
        chdir: dir, evidence_dir: dir, replay: {seeds: [2, 11], workers: workers})
      yield result, dir
    end
  end

  it "reproduces a sharded failure with the same stock worker arguments" do
    run_fixture("expect($corpus_replay_state).to eq(:ready)") do |result, dir|
      expect(result[:status]).to eq("app-order-dependent")
      stock = %w[bundle exec rspec spec/state_spec.rb spec/dependent_spec.rb spec/extra_1_spec.rb spec/extra_2_spec.rb]
      expect(result[:runs].values_at("stock-1", "stock-2").map { |run| run[:command] }).to eq(
        [[*stock, "--seed", "2"], [*stock, "--seed", "11"]]
      )
      expect(result.dig(:runs, "plur", :command)).to eq([plur_binary, "--first-is-1", "-n", "4", "--", "--seed", "2"])
      expect(result[:runs].values_at("stock-1", "stock-2").map { |run| run[:exit_status] }).to eq([0, 0])
      expect(result.dig(:replay, :report)).to include(
        count: 4, failures: 1, exit_status: 1,
        outcomes: result.dig(:runs, "plur", :report, :outcomes)
      )
      expect(Dir[File.join(dir, "replay-worker-*.stdout")].size).to eq(4)
    end
  end

  it "preserves disagreements that stock worker replay cannot reproduce" do
    run_fixture("expect(defined?(Plur::JsonRowsFormatter)).to be_nil") do |result|
      expect(result[:status]).to eq("different")
      expect(result[:replay]).to include(status: "different", differences: contain_exactly(:failures, :outcomes, :exit_status))
    end
  end

  it "records why the replay could not run when a worker role is missing" do
    run_fixture("expect($corpus_replay_state).to eq(:ready)", workers: 5) do |result|
      expect(result[:status]).to eq("different")
      expect(result[:replay]).to include(status: "unavailable", reason: /missing or unexpected worker roles/)
    end
  end
end
