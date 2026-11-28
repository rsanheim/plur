require "json"

profile = JSON.parse(File.read(ARGV.fetch(0)))
# Playwright's Chromium user namespace rule (https://playwright.dev/docs/docker).
profile.fetch("syscalls") << {comment: "Allow create user namespaces", names: %w[clone setns unshare],
                             action: "SCMP_ACT_ALLOW", args: [], includes: {}, excludes: {}}
puts JSON.generate(profile)
