package ports

import "context"

// TransactionalEmail sends transactional messages (never log bodies/passwords).
type TransactionalEmail interface {
	SendTempPassword(ctx context.Context, toEmail, tempPassword string) error
}
