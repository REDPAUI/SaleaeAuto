package saleae

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var saleaeErrorPattern = regexp.MustCompile(`^(\d+):\s*(.*)$`)

// RPCError is a Saleae error with its original code preserved.
type RPCError struct {
	Operation   string
	GRPCCode    codes.Code
	SaleaeCode  int
	SaleaeName  string
	Description string
}

func (e *RPCError) Error() string {
	name := e.SaleaeName
	if name == "" {
		name = "UNSPECIFIED"
	}
	return fmt.Sprintf("%s 失败: %s（gRPC=%s，Saleae=%s，错误码=%d）", e.Operation, e.Description, e.GRPCCode, name, e.SaleaeCode)
}

func wrapRPCError(operation string, err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return fmt.Errorf("%s 失败: %w", operation, err)
	}
	rpcErr := &RPCError{
		Operation:   operation,
		GRPCCode:    st.Code(),
		Description: st.Message(),
	}
	if st.Code() == codes.Aborted {
		if m := saleaeErrorPattern.FindStringSubmatch(st.Message()); m != nil {
			rpcErr.SaleaeCode, _ = strconv.Atoi(m[1])
			rpcErr.Description = strings.TrimSpace(m[2])
		}
	}
	rpcErr.SaleaeName = saleaeErrorName(rpcErr.SaleaeCode)
	return rpcErr
}

func saleaeErrorName(code int) string {
	switch code {
	case 1:
		return "INTERNAL_EXCEPTION"
	case 10:
		return "INVALID_REQUEST"
	case 20:
		return "LOAD_CAPTURE_FAILED"
	case 21:
		return "EXPORT_FAILED"
	case 50:
		return "MISSING_DEVICE"
	case 51:
		return "DEVICE_ERROR"
	case 52:
		return "OUT_OF_MEMORY"
	default:
		return "UNSPECIFIED"
	}
}

func trimVersion(major, minor, patch uint32) string {
	return fmt.Sprintf("%d.%d.%d", major, minor, patch)
}
