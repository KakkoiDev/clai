# bin/human/tsk and bin/agent/tsk share one core; same binary name, separate PATHs.
# VERSION names a CLI iteration: make human agent VERSION=v2 -> bin/human-v2/tsk, bin/agent-v2/tsk
VERSION ?= v1
# FEATURES picks the v3 agent changes compiled in: all, none, or a comma list of guide,end,dryrun,confirm,me,hint,onearg,manyc,manyu,topics,outfile.
FEATURES ?= all

.PHONY: all test human agent seed
all: human agent seed

human:
	go build -o bin/human$(if $(filter v1,$(VERSION)),,-$(VERSION))/tsk ./cmd/tsk-human

agent:
	go build -ldflags "-X github.com/KakkoiDev/clai/agent.Features=$(subst none,,$(FEATURES))" -o bin/agent$(if $(filter v1,$(VERSION)),,-$(VERSION))/tsk ./cmd/tsk-agent

seed:
	go build -o bin/tsk-seed ./cmd/tsk-seed

test:
	go vet ./... && go test ./...
