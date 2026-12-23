require "spec_helper"

RSpec.describe "plur self-update" do
  it "advertises a check without installing" do
    result = run_plur("self-update", "--help")
    expect(result.out).to include("Usage: plur self-update", "--check", "--dry-run")
  end

  it "directs a linked Homebrew installation to brew before contacting GitHub" do
    target = isolated_home.join("Cellar/plur/0.1.0/bin/plur")
    target.dirname.mkpath
    FileUtils.cp(plur_binary, target)
    link = isolated_home.join("plur")
    File.symlink(target, link)

    ["--check", "--dry-run"].each do |flag|
      _, err, status = Open3.capture3(link.to_s, "self-update", flag)
      expect(status.exitstatus).to eq(1)
      expect(err).to include("brew upgrade rsanheim/tap/plur")
    end
  end
end
