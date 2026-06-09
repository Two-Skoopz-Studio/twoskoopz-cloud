OUT_DIR = ./generated
PROTO_FILES := $(wildcard *.proto)
PROTO_BASENAMES := $(subst .proto,,$(PROTO_FILES))

all: go

go: $(addprefix $(OUT_DIR)/go/,$(PROTO_BASENAMES))

$(OUT_DIR)/go/%: %.proto
	@mkdir -p $@
	protoc --go_out=$@ --go_opt=paths=source_relative --go-grpc_out=$@ --go-grpc_opt=paths=source_relative $<

clean:
	rm -rf $(OUT_DIR)
