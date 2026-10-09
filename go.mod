module github.com/digitalocean/secrets-store-csi-driver-provider-do

go 1.27.1
toolchain go1.27.2

require (
	github.com/digitalocean/godo v1.208.0
	github.com/google/go-cmp v0.7.0
	golang.org/x/oauth2 v0.36.0
	google.golang.org/grpc v1.83.2
	gopkg.in/yaml.v3 v3.0.1
	sigs.k8s.io/secrets-store-csi-driver v1.5.3
)

require (
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-retryablehttp v0.7.7 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	golang.org/x/time v0.6.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)
