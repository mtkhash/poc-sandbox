package server

import (
	"context"
	"errors"

	"buf.build/go/protovalidate"
	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
)

// ValidateInterceptor は、届いたメッセージを .proto の protovalidate の注釈で確かめる（day71 ステップ1）。
// connect-go v2 用の connectrpc.com/validate/v2 がまだ公開されていないので、同じことを自分で書いた。
// v2 のインターセプターは呼び出し全体を包むので、ストリームの Receive を包んで1通ずつ確かめる。
func ValidateInterceptor() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			return next(ctx, spec, &validatingStream{ServerStream: stream})
		}
	}
}

type validatingStream struct {
	connect.ServerStream
}

func (s *validatingStream) Receive(msg any) error {
	if err := s.ServerStream.Receive(msg); err != nil {
		return err
	}
	m, ok := msg.(proto.Message)
	if !ok {
		return nil
	}
	if err := protovalidate.Validate(m); err != nil {
		var verr *protovalidate.ValidationError
		if errors.As(err, &verr) {
			return connect.NewError(connect.CodeInvalidArgument, verr.Error())
		}
		return connect.NewError(connect.CodeInternal, "validation failed")
	}
	return nil
}
