require "spec_helper"
require "json"

RSpec.describe "Corpus Redis isolation" do
  let(:hook) { ROOT_PATH.join("benchmarks", "corpus-redis-env.rb") }

  it "assigns separate Redis databases to stock and parallel workers" do
    {"single" => 1, "pair" => 2}.each do |mode, databases_per_worker|
      databases = ["", "1", "2", "3", "4"].flat_map do |worker|
        env = {"CORPUS_REDIS_MODE" => mode, "TEST_ENV_NUMBER" => worker, "RUBYOPT" => "-r#{hook}"}
        output, error, status = Open3.capture3(env, RbConfig.ruby, "-rjson", "-e", 'puts JSON.generate([ENV["REDIS_URL"], ENV["REDIS_URLS"]])')
        expect(status).to be_success, error
        url, urls = JSON.parse(output)
        selected = urls ? urls.split(",") : [url]
        expect(selected.size).to eq(databases_per_worker)
        selected
      end
      expect(databases.uniq).to eq(databases)
    end
  end
  it "allows a project to unset a service URL" do
    Dir.mktmpdir("corpus-redis-", ROOT_PATH.join("tmp")) do |dir|
      checkout = File.join(dir, "checkout")
      Dir.mkdir(checkout)
      manifest = File.join(dir, "manifest.yml")
      File.write(manifest, YAML.dump({
        "defaults" => {"container" => true},
        "projects" => [{"name" => "example", "ref" => "0" * 40, "repo" => File.join(dir, "missing"),
                        "services" => ["redis"], "env" => {"REDIS_URL" => nil}}]
      }))
      runner = ROOT_PATH.join("benchmarks", "corpus-runner.rb").to_s
      env = {"CORPUS_MANIFEST" => manifest, "CORPUS_CHECKOUT" => checkout, "CORPUS_EVIDENCE" => dir,
             "REDIS_URL" => "redis://should-be-unset:6379/0"}
      _, error, status = Open3.capture3(env, RbConfig.ruby, runner, "provision", "example")
      expect(status).to be_success, error
      result = JSON.parse(File.read(File.join(dir, "result.json")))
      expect(result.fetch("env").fetch("REDIS_URL")).to be_nil
      expect(result.fetch("status")).to eq("blocked")
    end
  end

end
