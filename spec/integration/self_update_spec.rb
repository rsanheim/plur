require "spec_helper"

RSpec.describe "plur self-update" do
  it "advertises a check without installing" do
    result = run_plur("self-update", "--help")
    expect(result.out).to include("Usage:\n  plur self-update", "--check", "--dry-run")
  end

  {
    "Cellar/plur/0.1.0/bin/plur" => "brew upgrade rsanheim/tap/plur",
    ".local/share/mise/installs/github-rsanheim-plur/0.1.0/plur" => "mise upgrade --bump github:rsanheim/plur",
    ".local/share/mise/installs/plur/0.1.0/plur" => "mise upgrade --bump plur"
  }.each do |path, command|
    it "recommends #{command} through a symlink" do
      target = isolated_home.join(path)
      target.dirname.mkpath
      FileUtils.cp(plur_binary, target)
      link = isolated_home.join("plur")
      File.symlink(target, link)

      _, err, status = Open3.capture3({"PATH" => ""}, link.to_s, "self-update")
      expect(status.exitstatus).to eq(1)
      expect(err).to include(command)
    end
  end
end
