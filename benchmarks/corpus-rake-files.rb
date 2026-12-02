# frozen_string_literal: true

require "json"
require "rake"
require "rake/testtask"

task_name = ARGV.fetch(0)
abort "TEST must be unset when resolving the upstream Rake file list" if ENV.key?("TEST")
load File.expand_path("Rakefile")
task = Rake::Task[task_name]
test_task = task.actions.first&.binding&.receiver
unless task.actions.one? && test_task.is_a?(Rake::TestTask)
  abort "#{task_name} must be one Rake::TestTask"
end

files = test_task.file_list.to_a
unless files.uniq == files && files.all? { |file| file.match?(%r{\A[\w.-]+(?:/[\w.-]+)*\.rb\z}) && File.file?(file) && !file.split("/").include?("..") }
  abort "#{task_name} did not select unique, literal Ruby files relative to the checkout"
end

abort "#{task_name} selected no files" if files.empty?

puts "rake-files: " + JSON.generate(files)
