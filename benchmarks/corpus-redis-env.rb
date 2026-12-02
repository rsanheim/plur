# frozen_string_literal: true

worker = ENV.fetch("TEST_ENV_NUMBER", "").to_i
case ENV.fetch("CORPUS_REDIS_MODE")
when "single"
  database = ENV.fetch("CORPUS_STOCK_ROLE", worker)
  ENV["REDIS_URL"] = "redis://redis:6379/#{database}"
when "pair"
  ENV["REDIS_URL"] = "redis://redis:6379/#{worker * 2}"
  ENV["REDIS_URLS"] = [worker * 2, worker * 2 + 1].map { |db| "redis://redis:6379/#{db}" }.join(",")
else
  abort "unknown corpus Redis mode"
end
