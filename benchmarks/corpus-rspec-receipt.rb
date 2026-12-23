# frozen_string_literal: true

require "json"

if ARGV.include?("Plur::JsonRowsFormatter")
  argv = ARGV.dup
  roles = ENV.to_h.slice("PARALLEL_TEST_GROUPS", "TEST_ENV_NUMBER")
  RSpec.configure do |config|
    config.before(:suite) do
      receipt = {argv: argv, seed: config.seed, roles: roles}
      File.write(File.join(ENV.fetch("CORPUS_REPLAY_RECEIPTS"), "#{Process.pid}.json"), JSON.generate(receipt))
    end
  end
end
