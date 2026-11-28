require "spec_helper"
require "yaml"

RSpec.describe "Container benchmark manifest" do
  let(:runner) { ROOT_PATH.join("benchmarks", "corpus-runner.rb").to_s }

  def invoke(manifest, *args)
    Open3.capture3({"CORPUS_MANIFEST" => manifest.to_s}, RbConfig.ruby, runner, *args)
  end

  it "selects pinned projects and resolves their service profiles" do
    manifest = ROOT_PATH.join("benchmarks", "corpus.yml")
    stdout, stderr, status = invoke(manifest, "list", "rack", "cfp-app")
    expect(status).to be_success, stderr
    expect(stdout.lines(chomp: true)).to eq(%w[rack cfp-app])
    expect(invoke(manifest, "services", "rack").first).to be_empty
    expect(invoke(manifest, "services", "cfp-app").first.lines(chomp: true)).to include("postgres")
    expect(invoke(manifest, "list", "missing").last).not_to be_success
  end

  it "rejects mutable upstream references before provisioning" do
    Dir.mktmpdir("corpus-manifest-", ROOT_PATH.join("tmp")) do |dir|
      path = File.join(dir, "manifest.yml")
      File.write(path, YAML.dump("projects" => [{"name" => "example", "ref" => "main"}]))
      _, stderr, status = invoke(path, "list")
      expect(status).not_to be_success
      expect(stderr).to include("full commit SHA")
    end
  end
end
