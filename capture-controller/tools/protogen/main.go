// Command protogen generates the Saleae gRPC Go bindings without requiring a
// protoc binary. It parses proto/saleae/grpc/saleae.proto with the pure-Go
// protocompile parser and feeds a CodeGeneratorRequest to the standard
// protoc-gen-go plugins.
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/pluginpb"
)

const (
	moduleName = "github.com/w52bai/saleae-auto/capture-controller"
	target     = "saleae/grpc/saleae.proto"
	goPackage  = moduleName + "/internal/saleae/pb;pb"
)

func main() {
	protoDir := filepath.Join("..", "..", "proto")
	outDir := filepath.Join("..", "..")

	compiler := protocompile.Compiler{
		Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{
			ImportPaths: []string{protoDir},
		}),
	}
	files, err := compiler.Compile(context.Background(), target)
	if err != nil {
		log.Fatalf("compile %s: %v", target, err)
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{target},
		Parameter:      proto.String("module=" + moduleName + ",M" + target + "=" + goPackage),
	}
	var collect func(fd protoreflect.FileDescriptor)
	seen := map[string]bool{}
	collect = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		imports := fd.Imports()
		for i := 0; i < imports.Len(); i++ {
			collect(imports.Get(i).FileDescriptor)
		}
		req.ProtoFile = append(req.ProtoFile, protodesc.ToFileDescriptorProto(fd))
	}
	collect(files[0])

	run("protoc-gen-go", req, outDir)
	run("protoc-gen-go-grpc", req, outDir)
}

func run(bin string, req *pluginpb.CodeGeneratorRequest, outDir string) {
	input, err := proto.Marshal(req)
	if err != nil {
		log.Fatalf("%s: marshal request: %v", bin, err)
	}
	cmd := exec.Command(bin)
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		log.Fatalf("%s: %v\n%s", bin, err, stderr.String())
	}
	var resp pluginpb.CodeGeneratorResponse
	if err = proto.Unmarshal(stdout.Bytes(), &resp); err != nil {
		log.Fatalf("%s: unmarshal response: %v", bin, err)
	}
	if resp.Error != nil {
		log.Fatalf("%s: %s", bin, resp.GetError())
	}
	for _, f := range resp.File {
		path := filepath.Join(outDir, filepath.FromSlash(f.GetName()))
		if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			log.Fatalf("%s: %v", bin, err)
		}
		if err = os.WriteFile(path, []byte(f.GetContent()), 0o644); err != nil {
			log.Fatalf("%s: %v", bin, err)
		}
		fmt.Printf("wrote %s\n", path)
	}
}
