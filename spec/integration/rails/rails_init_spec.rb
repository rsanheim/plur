require "spec_helper"

RSpec.describe "plur rails:init command" do
  def create_rails_project(dir, database_yml:)
    FileUtils.mkdir_p(File.join(dir, "config"))
    File.write(File.join(dir, "Gemfile"), "source 'https://rubygems.org'\ngem 'rails'\n")
    File.write(File.join(dir, "config/application.rb"), "# Rails app\n")
    File.write(File.join(dir, "config/database.yml"), database_yml)
  end

  context "with a postgresql Rails project" do
    it "adds TEST_ENV_NUMBER to the test database name" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          default: &default
            adapter: postgresql
            pool: 5

          test:
            <<: *default
            database: myapp_test
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("Updated config/database.yml")

          content = File.read("config/database.yml")
          expect(content).to include("myapp_test<%= ENV['TEST_ENV_NUMBER'] %>")
        end
      end
    end
  end

  context "with multi-database configuration" do
    it "adds TEST_ENV_NUMBER to all database names in the test section" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          default: &default
            adapter: postgresql
            pool: 5

          test:
            primary:
              <<: *default
              database: myapp_test
            cache:
              <<: *default
              database: myapp_test_cache
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("Updated config/database.yml")

          content = File.read("config/database.yml")
          expect(content).to include("myapp_test<%= ENV['TEST_ENV_NUMBER'] %>")
          expect(content).to include("myapp_test_cache<%= ENV['TEST_ENV_NUMBER'] %>")
        end
      end
    end
  end

  context "with quoted database names" do
    it "inserts TEST_ENV_NUMBER inside quotes" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          default: &default
            adapter: postgresql
            pool: 5

          test:
            <<: *default
            database: "myapp_test"
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("Updated config/database.yml")

          content = File.read("config/database.yml")
          expect(content).to include(%(database: "myapp_test<%= ENV['TEST_ENV_NUMBER'] %>"))
        end
      end
    end
  end

  context "with inline comments on database lines" do
    it "keeps comments and places TEST_ENV_NUMBER before them" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            database: myapp_test # default db
        YAML

        Dir.chdir(dir) do
          run_plur("rails:init")
          content = File.read("config/database.yml")
          expect(content).to include("database: myapp_test<%= ENV['TEST_ENV_NUMBER'] %> # default db")
        end
      end
    end
  end

  context "idempotency" do
    it "detects already-configured projects and makes no changes" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          default: &default
            adapter: postgresql
            pool: 5

          test:
            <<: *default
            database: myapp_test
        YAML

        Dir.chdir(dir) do
          run_plur("rails:init")
          first_content = File.read("config/database.yml")

          result = run_plur("rails:init")
          second_content = File.read("config/database.yml")

          expect(first_content).to eq(second_content)
          expect(result.out).to include("already configured")
        end
      end
    end
  end

  context "dry-run mode" do
    it "shows proposed changes without modifying files" do
      Dir.mktmpdir do |dir|
        db_yml = <<~YAML
          default: &default
            adapter: postgresql
            pool: 5

          test:
            <<: *default
            database: myapp_test
        YAML

        create_rails_project(dir, database_yml: db_yml)

        Dir.chdir(dir) do
          result = run_plur("--dry-run", "rails:init")

          expect(result.out).to include("[dry-run]")
          expect(result.out).to include("TEST_ENV_NUMBER")
          expect(result.out).to include("Run 'plur rails:init' without --dry-run")

          current_content = File.read("config/database.yml")
          expect(current_content).to eq(db_yml)
        end
      end
    end
  end

  context "outside a Rails project" do
    it "fails with a clear error" do
      Dir.mktmpdir do |dir|
        Dir.chdir(dir) do
          result = run_plur("rails:init", allow_error: true)
          expect(result.exit_status).not_to eq(0)
          expect(result.err).to include("config/database.yml not found")
        end
      end
    end
  end

  context "next steps" do
    it "shows follow-up commands after making changes" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          default: &default
            adapter: postgresql
            pool: 5

          test:
            <<: *default
            database: myapp_test
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("plur rails db:test:prepare")
          expect(result.out).not_to include("RAILS_ENV=test")
          expect(result.out).to include("plur spec")
        end
      end
    end
  end

  context "warnings" do
    it "warns about .env.test files with service URLs" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            database: myapp_test<%= ENV['TEST_ENV_NUMBER'] %>
        YAML

        File.write(File.join(dir, ".env.test"), "REDIS_URL=redis://localhost:6379/0\n")

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include(".env.test")
          expect(result.out).to include("service URLs")
        end
      end
    end

    it "warns clearly when sqlite3 test database is detected" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            adapter: sqlite3
            database: storage/test.sqlite3
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("sqlite3")
          expect(result.out).to include("not currently supported")
        end
      end
    end

    it "warns when cable test redis URL has no /N database index" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            database: myapp_test<%= ENV['TEST_ENV_NUMBER'] %>
        YAML

        File.write(File.join(dir, "config/cable.yml"), <<~YAML)
          test:
            adapter: redis
            url: redis://localhost:6379
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("config/cable.yml")
          expect(result.out).to include("without a /N database index")
        end
      end
    end
  end

  context "with a mysql Rails project" do
    it "adds TEST_ENV_NUMBER to the test database name" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          default: &default
            adapter: mysql2
            pool: 5

          test:
            <<: *default
            database: myapp_test
        YAML

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("Updated config/database.yml")

          content = File.read("config/database.yml")
          expect(content).to include("myapp_test<%= ENV['TEST_ENV_NUMBER'] %>")
        end
      end
    end
  end

  it "isolates a Redis URL inside an existing ERB expression" do
    Dir.mktmpdir("rails-init-", ROOT_PATH.join("tmp")) do |dir|
      create_rails_project(dir, database_yml: "test:\n  database: myapp_test\n")
      File.write(File.join(dir, "config/cable.yml"), <<~YAML)
        test:
          adapter: redis
          url: <%= ENV.fetch("OFN_REDIS_CABLE_URL", "redis://localhost:6379/1") %>
      YAML

      Dir.chdir(dir) do
        run_plur("rails:init")
        content = File.read("config/cable.yml")
        allow(ENV).to receive(:fetch).and_call_original
        allow(ENV).to receive(:fetch).with("TEST_ENV_NUMBER", "1").and_return("3")
        expect(YAML.safe_load(ERB.new(content).result).dig("test", "url")).to eq("redis://localhost:6379/3")
        allow(ENV).to receive(:fetch).with("OFN_REDIS_CABLE_URL", anything).and_return("redis://custom:6379/8")
        expect(YAML.safe_load(ERB.new(content).result).dig("test", "url")).to eq("redis://custom:6379/8")
        run_plur("rails:init")
        expect(File.read("config/cable.yml")).to eq(content)
      end
    end
  end

  {
    "an ERB host in a plain URL" => 'redis://<%= ENV.fetch("REDIS_HOST", "redis") %>:6379/1',
    "a single-quoted Ruby default" => "<%= ENV.fetch('OFN_REDIS_CABLE_URL', 'redis://redis:6379/1') %>"
  }.each do |description, url|
    it "isolates #{description}" do
      Dir.mktmpdir("rails-init-", ROOT_PATH.join("tmp")) do |dir|
        create_rails_project(dir, database_yml: "test:\n  database: myapp_test\n")
        File.write(File.join(dir, "config/cable.yml"), "test:\n  adapter: redis\n  url: #{url}\n")

        Dir.chdir(dir) do
          run_plur("rails:init")
          content = File.read("config/cable.yml")
          allow(ENV).to receive(:fetch).and_call_original
          allow(ENV).to receive(:fetch).with("TEST_ENV_NUMBER", "1").and_return("1", "3")
          expect(YAML.safe_load(ERB.new(content).result).dig("test", "url")).to eq("redis://redis:6379/1")
          expect(YAML.safe_load(ERB.new(content).result).dig("test", "url")).to eq("redis://redis:6379/3")
          if description == "a single-quoted Ruby default"
            allow(ENV).to receive(:fetch).with("OFN_REDIS_CABLE_URL", anything).and_return("redis://custom:6379/8")
            expect(YAML.safe_load(ERB.new(content).result).dig("test", "url")).to eq("redis://custom:6379/8")
          end
          run_plur("rails:init")
          expect(File.read("config/cable.yml")).to eq(content)
        end
      end
    end
  end

  it "isolates multiple Redis URLs without changing comments" do
    Dir.mktmpdir("rails-init-", ROOT_PATH.join("tmp")) do |dir|
      create_rails_project(dir, database_yml: "test:\n  database: myapp_test\n")
      File.write(File.join(dir, "config/cable.yml"), <<~YAML)
        test:
          urls: [redis://one:6379/1, redis://two:6379/2] # redis://comment:6379/3
          url: <%= ENV.fetch("FIRST", "redis://one:6379/1") || ENV.fetch("SECOND", "redis://two:6379/2") %>
      YAML

      Dir.chdir(dir) do
        run_plur("rails:init")
        content = File.read("config/cable.yml")
        allow(ENV).to receive(:fetch).and_call_original
        allow(ENV).to receive(:fetch).with("TEST_ENV_NUMBER", anything).and_return("4")
        config = YAML.safe_load(ERB.new(content).result).fetch("test")
        expect(config.fetch("urls")).to eq(["redis://one:6379/4", "redis://two:6379/4"])
        expect(config.fetch("url")).to eq("redis://one:6379/4")
        expect(content).to include("# redis://comment:6379/3")
        run_plur("rails:init")
        expect(File.read("config/cable.yml")).to eq(content)
      end
    end
  end

  context "cable.yml idempotency" do
    it "detects already-configured cable.yml and makes no changes" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            database: myapp_test<%= ENV['TEST_ENV_NUMBER'] %>
        YAML

        cable_yml = <<~YAML
          test:
            adapter: redis
            url: redis://localhost:6379/<%= ENV.fetch('TEST_ENV_NUMBER', '0').to_i %>
        YAML
        File.write(File.join(dir, "config/cable.yml"), cable_yml)

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("config/cable.yml: already configured")

          expect(File.read("config/cable.yml")).to eq(cable_yml)
        end
      end
    end
  end

  context "warnings for known service config files" do
    it "warns when sidekiq config is present" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            database: myapp_test<%= ENV['TEST_ENV_NUMBER'] %>
        YAML

        FileUtils.mkdir_p(File.join(dir, "config"))
        File.write(File.join(dir, "config/sidekiq.yml"), "queues:\n  - default\n")

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("config/sidekiq.yml")
          expect(result.out).to include("Sidekiq")
        end
      end
    end

    it "warns when elasticsearch initializer is present" do
      Dir.mktmpdir do |dir|
        create_rails_project(dir, database_yml: <<~YAML)
          test:
            database: myapp_test<%= ENV['TEST_ENV_NUMBER'] %>
        YAML

        FileUtils.mkdir_p(File.join(dir, "config/initializers"))
        File.write(File.join(dir, "config/initializers/elasticsearch.rb"), "# elasticsearch config\n")

        Dir.chdir(dir) do
          result = run_plur("rails:init")
          expect(result.out).to include("config/initializers/elasticsearch.rb")
          expect(result.out).to include("Elasticsearch")
        end
      end
    end
  end

  context "validation guardrails" do
    it "fails without writing when transformed yaml would be invalid" do
      Dir.mktmpdir do |dir|
        db_yml = <<~YAML
          test:
            database: [myapp_test]
        YAML
        create_rails_project(dir, database_yml: db_yml)

        Dir.chdir(dir) do
          result = run_plur("rails:init", allow_error: true)
          expect(result.exit_status).not_to eq(0)
          expect(result.err).to include("failed validation")

          current_content = File.read("config/database.yml")
          expect(current_content).to eq(db_yml)
        end
      end
    end
  end
end
