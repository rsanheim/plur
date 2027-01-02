require "spec_helper"

RSpec.describe "plur config init command" do
  let(:test_dir) { Dir.mktmpdir }

  describe "creating local config files" do
    it "creates a simple config file by default" do
      output, _, status = Dir.chdir(test_dir) do
        Open3.capture3(plur_binary, "config", "init")
      end

      expect(status).to be_success
      expect(output).to include("Created .plur.toml with simple template")

      config_content = File.read(File.join(test_dir, ".plur.toml"))
      expect(config_content).to include("workers = 4")
      expect(config_content).to include("cmd = [\"bundle\", \"exec\", \"rspec\"]")
    end

    it "creates a Rails config with --template=rails" do
      output, _, status = Dir.chdir(test_dir) do
        Open3.capture3(plur_binary, "config", "init", "--template=rails")
      end

      expect(status).to be_success
      expect(output).to include("Created .plur.toml with rails template")

      config_content = File.read(File.join(test_dir, ".plur.toml"))
      expect(config_content).to include("workers = 8")
      expect(config_content).to include("cmd = [\"bin/rspec\"]")
      expect(config_content).not_to include("[job.rails]")
      expect(config_content).not_to include("[job.rake]")
      expect(config_content).not_to include("RAILS_ENV")
    end

    it "creates a Minitest config with --template=minitest" do
      output, _, status = Dir.chdir(test_dir) do
        Open3.capture3(plur_binary, "config", "init", "--template=minitest")
      end

      expect(status).to be_success
      expect(output).to include("Created .plur.toml with minitest template")

      config_content = File.read(File.join(test_dir, ".plur.toml"))
      expect(config_content).to include("cmd = [\"bundle\", \"exec\", \"ruby\", \"-Itest\"]")
    end
  end

  it "reads the destination, overwrite flag, and template from [config.init]" do
    path = isolated_home.join(".plur.toml")
    path.write("workers = 1")
    File.write(File.join(test_dir, ".plur.toml"), <<~TOML)
      [config.init]
      global = true
      force = true
      template = "minitest"
    TOML

    run_plur("-C", test_dir, "config", "init")

    expect(path.read).to include('cmd = ["bundle", "exec", "ruby", "-Itest"]')
  end

  describe "error handling" do
    it "fails if config file already exists" do
      # Create existing config
      File.write(File.join(test_dir, ".plur.toml"), "existing = true")

      _, error, status = Dir.chdir(test_dir) do
        Open3.capture3(plur_binary, "config", "init")
      end

      expect(status).not_to be_success
      expect(error).to include("already exists")
      expect(error).to include("use --force to overwrite")
    end

    it "overwrites existing config with --force" do
      # Create existing config
      File.write(File.join(test_dir, ".plur.toml"), "existing = true")

      output, _, status = Dir.chdir(test_dir) do
        Open3.capture3(plur_binary, "config", "init", "--force")
      end

      expect(status).to be_success
      expect(output).to include("Created .plur.toml")

      # Should have new content, not old
      config_content = File.read(File.join(test_dir, ".plur.toml"))
      expect(config_content).not_to include("existing = true")
      expect(config_content).to include("workers = 4")
    end

    it "fails with unknown template" do
      _, error, status = Dir.chdir(test_dir) do
        Open3.capture3(plur_binary, "config", "init", "--template=unknown")
      end

      expect(status).not_to be_success
      expect(error).to include("unknown template")
      expect(error).to include("available: simple, rails, minitest")
    end
  end
end
