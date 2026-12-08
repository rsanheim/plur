# frozen_string_literal: true

require "json"
require "zlib"

module Plur
  # PLUR_SPLIT maps a spec file to [bucket count, this worker's buckets],
  # e.g. {"spec/slow_spec.rb": [64, [0, 2, 5]]}. Every worker loads the whole
  # file and hashes the same scoped ids, so each example runs in exactly one
  # worker.
  # Keys match rerun_file_path, so shared examples split with the spec that
  # includes them. SPLIT_IDS holds the ids seen per split file, for plur's guard.
  unless const_defined?(:SPLIT_IDS, false)
    split_plan = ENV["PLUR_SPLIT"].to_s.empty? ? {} : JSON.parse(ENV["PLUR_SPLIT"])
    SPLIT_IDS = split_plan.transform_values { {} }

    unless split_plan.empty?
      RSpec.configuration.filter_run_excluding scoped_id: ->(scoped_id, metadata) {
        file = metadata[:rerun_file_path].delete_prefix("./")
        count, indexes = split_plan[file]
        next false unless count

        SPLIT_IDS[file][scoped_id] = true
        !indexes.include?(Zlib.crc32(scoped_id) % count)
      }
    end
  end

  # A streaming JSON formatter for plur that outputs one JSON object per line
  # Based on TurboTests::JsonRowsFormatter but simplified for plur usage
  class JsonRowsFormatter
    # Placeholders for numbers - Go replaces with actual incrementing numbers
    FAILURE_PLACEHOLDER = "‽" unless const_defined?(:FAILURE_PLACEHOLDER, false)
    PENDING_PLACEHOLDER = "‽" unless const_defined?(:PENDING_PLACEHOLDER, false)

    attr_reader :output
    RSpec::Core::Formatters.register(
      self,
      :start,
      :close,
      :example_failed,
      :example_passed,
      :example_pending,
      :example_group_started,
      :example_group_finished,
      :message,
      :seed,
      :dump_failures,
      :dump_pending,
      :dump_summary
    )

    def initialize(output)
      @output = output
      @separator = ENV["PLUR_FORMATTER_SEPARATOR"] || "PLUR_JSON:"
    end

    # RSpec filters examples before start, so the split ids are complete here.
    def start(notification)
      summary = {count: notification.count, load_time: notification.load_time}
      unless SPLIT_IDS.empty?
        summary[:split] = SPLIT_IDS.transform_values do |ids|
          {count: ids.size, digest: Zlib.crc32(ids.keys.sort.join(",")).to_s(16)}
        end
      end
      output_row(type: :load_summary, summary: summary)
    end

    def example_group_started(notification)
      @group_started_at = Process.clock_gettime(Process::CLOCK_MONOTONIC) if top_level?(notification.group)
      output_row(
        type: :group_started,
        group: {
          description: notification.group.description,
          file_path: notification.group.file_path,
          line_number: group_line_number(notification.group)
        }
      )
    end

    # A top-level group's run_time covers its examples plus the context hooks
    # and per-example overhead around them: what the file costs a worker.
    def example_group_finished(notification)
      group = {description: notification.group.description}
      if top_level?(notification.group)
        group[:file_path] = notification.group.file_path
        group[:run_time] = Process.clock_gettime(Process::CLOCK_MONOTONIC) - @group_started_at
      end
      output_row(type: :group_finished, group: group)
    end

    def example_passed(notification)
      output_row(
        type: :example_passed,
        example: example_to_json(notification.example)
      )
    end

    def example_pending(notification)
      output_row(
        type: :example_pending,
        example: example_to_json(notification.example)
      )
    end

    def example_failed(notification)
      output_row(
        type: :example_failed,
        example: example_to_json(notification.example)
      )
    end

    def seed(notification)
      output_row(
        type: :seed,
        seed: notification.seed
      )
    end

    def close(notification)
      output_row(
        type: :close
      )
    end

    def message(notification)
      output_row(
        type: :message,
        message: notification.message
      )
    end

    # Sends formatted failures WITHOUT "Failures:" header (Go adds that once).
    # Uses our own placeholder for the index since each formatter runs in its own process and can't know the global failure count.
    def dump_failures(notification)
      return if notification.failure_notifications.empty?

      formatted_without_headers = ""
      notification.failure_notifications.each do |n|
        formatted_without_headers += n.fully_formatted(FAILURE_PLACEHOLDER)
      end

      output_row(
        type: :dump_failures,
        formatted_output: formatted_without_headers
      )
    end

    # Sends formatted pending WITHOUT "Pending:" header (Go adds that once).
    # Uses placeholder instead of actual numbers since each formatter
    # runs in its own process and can't know the global pending count.
    def dump_pending(notification)
      return if notification.pending_notifications.empty?

      formatted_without_headers = ""
      notification.pending_notifications.each do |n|
        formatted_without_headers += n.fully_formatted(PENDING_PLACEHOLDER)
      end

      output_row(
        type: :dump_pending,
        formatted_output: formatted_without_headers
      )
    end

    # Capture the fully formatted summary with colors
    def dump_summary(summary)
      output_row(
        type: :dump_summary,
        formatted_output: summary.fully_formatted,
        totals_line: summary.totals_line,
        colorized_totals_line: summary.colorized_totals_line,
        example_count: summary.example_count,
        failure_count: summary.failure_count,
        pending_count: summary.pending_count,
        errors_outside_of_examples_count: summary.errors_outside_of_examples_count,
        duration: summary.duration,
        load_time: summary.load_time
      )
    end

    private

    def example_to_json(example)
      metadata = example_metadata(example)
      {
        id: safe_call(example, :id),
        description: example.description,
        full_description: example.full_description,
        location: example.location,
        file_path: example.file_path,
        absolute_file_path: metadata[:absolute_file_path],
        line_number: example_line_number(example, metadata),
        location_rerun_argument: safe_call(example, :location_rerun_argument),
        scoped_id: metadata[:scoped_id],
        status: example.execution_result.status,
        run_time: example.execution_result.run_time,
        pending_message: example.execution_result.pending_message
      }
    end

    # Prefer the RSpec-supplied metadata line number; fall back to parsing
    # location for older RSpec versions or doubles that omit metadata.
    def example_line_number(example, metadata)
      metadata[:line_number] || example.location.to_s.split(":").last.to_i
    end

    def group_line_number(group)
      metadata = example_metadata(group)
      metadata[:line_number] || group.location.to_s.split(":").last.to_i
    end

    def top_level?(group)
      !example_metadata(group)[:parent_example_group]
    end

    def example_metadata(example_or_group)
      example_or_group.respond_to?(:metadata) ? (example_or_group.metadata || {}) : {}
    end

    def safe_call(obj, method)
      return nil unless obj.respond_to?(method)
      obj.public_send(method)
    rescue
      nil
    end

    def output_row(obj)
      output.puts @separator + obj.to_json
      output.flush
    end
  end
end
