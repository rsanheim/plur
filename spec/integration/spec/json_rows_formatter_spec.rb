require "rspec"
require "json"
require_relative "../../../internal/framework/rspec/formatter"

RSpec.describe Plur::JsonRowsFormatter do
  let(:output) { StringIO.new }
  let(:formatter) { described_class.new(output) }

  def json_messages
    output.string.lines.map do |line|
      next unless line.start_with?("PLUR_JSON:")
      JSON.parse(line.sub("PLUR_JSON:", ""))
    end.compact
  end

  describe "#start" do
    it "outputs a load_summary message with count and load time" do
      notification = double("notification", count: 5, load_time: 0.123)

      formatter.start(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]).to eq({
        "type" => "load_summary",
        "summary" => {
          "count" => 5,
          "load_time" => 0.123
        }
      })
    end
  end

  describe "#example_passed" do
    it "outputs a passed example message with full identity metadata" do
      example = double("example",
        id: "./spec/foo_spec.rb[1:1]",
        full_description: "MyClass does something",
        location: "./spec/foo_spec.rb:10",
        file_path: "./spec/foo_spec.rb",
        location_rerun_argument: "./spec/foo_spec.rb:10",
        metadata: {
          line_number: 10,
          scoped_id: "1:1"
        },
        execution_result: double("result",
          status: :passed,
          run_time: 0.01,
          exception: nil))
      notification = double("notification", example: example)

      formatter.example_passed(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      example_json = messages[0]["example"]
      expect(messages[0]["type"]).to eq("example_passed")
      expect(example_json).to include(
        "id" => "./spec/foo_spec.rb[1:1]",
        "full_description" => "MyClass does something",
        "location" => "./spec/foo_spec.rb:10",
        "file_path" => "./spec/foo_spec.rb",
        "line_number" => 10,
        "location_rerun_argument" => "./spec/foo_spec.rb:10",
        "scoped_id" => "1:1",
        "status" => "passed",
        "run_time" => 0.01
      )
    end

    it "falls back to parsing location when metadata is absent" do
      example = double("example",
        full_description: "old style",
        location: "./spec/legacy_spec.rb:42",
        file_path: "./spec/legacy_spec.rb",
        execution_result: double("result",
          status: :passed,
          run_time: 0.5,
          exception: nil))
      notification = double("notification", example: example)

      formatter.example_passed(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]["example"]["line_number"]).to eq(42)
    end
  end

  describe "#example_failed" do
    # Per-example failure detail (class/message/backtrace) is intentionally NOT
    # serialized: plur's displayed failure block comes entirely from
    # #dump_failures (fully_formatted), and the Go side never reads per-example
    # exception data. Emitting it here just duplicated a backtrace-filtering pass
    # per failure. The identity fields still flow through example_to_json; the
    # displayed failure output is covered by #dump_failures and the golden test.
    it "outputs a failed example message with identity metadata and no exception payload" do
      example = double("example",
        id: "./spec/foo_spec.rb[1:2]",
        full_description: "MyClass fails",
        location: "./spec/foo_spec.rb:20",
        file_path: "./spec/foo_spec.rb",
        location_rerun_argument: "./spec/foo_spec.rb:20",
        metadata: {line_number: 20, scoped_id: "1:2"},
        execution_result: double("result",
          status: :failed,
          run_time: 0.02))
      notification = double("notification", example: example)

      formatter.example_failed(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]["type"]).to eq("example_failed")
      expect(messages[0]["example"]["status"]).to eq("failed")
      expect(messages[0]["example"]).not_to have_key("exception")
    end
  end

  describe "#example_group_started" do
    it "outputs the group's file path" do
      group = double("group", file_path: "./spec/my_class_spec.rb")
      notification = double("notification", group: group)

      formatter.example_group_started(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]).to eq({
        "type" => "group_started",
        "group" => {
          "file_path" => "./spec/my_class_spec.rb"
        }
      })
    end
  end

  describe "#dump_failures" do
    # We are using real rspec objects as much as possible to try and catch any regressions
    # in in between rspec versions.
    it "outputs a dump_failures message when there are failures" do
      error = nil
      # force a failure and catch it to use in our test
      begin
        expect(2).to eq(3)
      rescue RSpec::Expectations::ExpectationNotMetError => e
        error = e
      end
      result = RSpec::Core::Example::ExecutionResult.new
      result.started_at = Time.now
      result.record_finished(:failed, Time.now)
      result.exception = error

      example_group = class_double(RSpec::Core::ExampleGroup, description: "TestGroup")
      allow(example_group).to receive(:parent_groups).and_return([example_group])

      example = instance_double(
        RSpec::Core::Example,
        description: "Example failed",
        full_description: "TestGroup Example failed",
        example_group: example_group,
        execution_result: result,
        location: "./spec/example_spec.rb:10",
        location_rerun_argument: "./spec/example_spec.rb:10",
        metadata: {shared_group_inclusion_backtrace: []}
      )

      failure_notification = RSpec::Core::Notifications::ExampleNotification.for(example)
      notification = Struct.new(:failure_notifications).new([failure_notification])

      formatter.dump_failures(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]["type"]).to eq("dump_failures")
      expect(messages[0]["formatted_output"]).to include(described_class::FAILURE_PLACEHOLDER + ")")
      expect(messages[0]["formatted_output"]).to include("Example failed")
      expect(messages[0]["formatted_output"]).to include(File.basename(__FILE__))
    end

    it "outputs nothing when there are no failures" do
      notification = double("notification", failure_notifications: [])

      formatter.dump_failures(notification)

      messages = json_messages
      expect(messages).to be_empty
    end
  end

  describe "#dump_pending" do
    it "outputs a dump_pending message when there are pending specs" do
      # Following RSpec's own test pattern: real ExecutionResult + instance_double Example
      result = RSpec::Core::Example::ExecutionResult.new
      result.started_at = Time.now
      result.record_finished(:pending, Time.now)
      result.pending_message = "Not yet implemented"

      example_group = class_double(RSpec::Core::ExampleGroup, description: "TestGroup")
      allow(example_group).to receive(:parent_groups).and_return([example_group])

      example = instance_double(
        RSpec::Core::Example,
        description: "Example pending",
        full_description: "TestGroup Example pending",
        example_group: example_group,
        execution_result: result,
        location: "./spec/example_spec.rb:20",
        location_rerun_argument: "./spec/example_spec.rb:20",
        metadata: {shared_group_inclusion_backtrace: []}
      )

      pending_notification = RSpec::Core::Notifications::ExampleNotification.for(example)
      notification = Struct.new(:pending_notifications).new([pending_notification])

      formatter.dump_pending(notification)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]["type"]).to eq("dump_pending")
      expect(messages[0]["formatted_output"]).to include(Plur::JsonRowsFormatter::PENDING_PLACEHOLDER + ")")
      expect(messages[0]["formatted_output"]).to include("Example pending")
    end

    it "outputs nothing when there are no pending specs" do
      notification = double("notification", pending_notifications: [])

      formatter.dump_pending(notification)

      messages = json_messages
      expect(messages).to be_empty
    end
  end

  describe "#dump_summary" do
    it "outputs a dump_summary message" do
      summary = double("summary",
        fully_formatted: "Finished in 1.23 seconds\n10 examples, 0 failures",
        example_count: 10,
        failure_count: 0,
        pending_count: 0,
        errors_outside_of_examples_count: 0)

      formatter.dump_summary(summary)

      messages = json_messages
      expect(messages.size).to eq(1)
      expect(messages[0]).to eq({
        "type" => "dump_summary",
        "formatted_output" => "Finished in 1.23 seconds\n10 examples, 0 failures",
        "example_count" => 10,
        "failure_count" => 0,
        "pending_count" => 0,
        "errors_outside_of_examples_count" => 0
      })
    end
  end

  describe "output format" do
    it "prefixes each JSON line with the separator" do
      notification = double("notification", message: "hello")

      formatter.message(notification)

      lines = output.string.lines
      expect(lines.size).to eq(1)
      expect(lines[0]).to start_with("PLUR_JSON:")
      expect(lines[0]).to include('"type":"message"')
    end
  end
end
