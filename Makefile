# bin/human/tsk and bin/agent/tsk share one core; same binary name, separate PATHs.
# VERSION names an agent-CLI iteration: make agent VERSION=v2 -> bin/agent-v2/tsk
VERSION ?= v1

.PHONY: all test human agent seed
all: human agent seed

human:
	go build -o bin/human/tsk ./cmd/tsk-human

agent:
	go build -o bin/agent$(if $(filter v1,$(VERSION)),,-$(VERSION))/tsk ./cmd/tsk-agent

seed:
	go build -o bin/tsk-seed ./cmd/tsk-seed

test:
	go vet ./... && go test ./...
