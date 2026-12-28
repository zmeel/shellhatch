package passkey

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Record is the one registered passkey. It holds a public key, no secret.
type Record struct {
	UserHandle []byte              `json:"userHandle"`
	Credential webauthn.Credential `json:"credential"`
}

const (
	fileName      = "passkey.json"
	temporaryName = "passkey.json.new"
)

// Store keeps the record in one file. It cannot reach outside its folder.
type Store struct {
	folder *os.Root
}

// OpenStore uses a file in the given folder.
func OpenStore(folder string) (Store, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return Store{}, fmt.Errorf("open the passkey folder: %w", err)
	}
	return Store{folder: root}, nil
}

// load returns nil when no passkey has been registered yet. A damaged file is
// an error, because treating it as "no passkey" would hide the damage.
func (s Store) load() (*Record, error) {
	content, err := s.folder.ReadFile(fileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the passkey: %w", err)
	}
	var record Record
	if err := json.Unmarshal(content, &record); err != nil {
		return nil, fmt.Errorf("the passkey file is damaged: %w", err)
	}
	if len(record.UserHandle) == 0 || len(record.Credential.PublicKey) == 0 {
		return nil, errors.New("the passkey file is incomplete")
	}
	return &record, nil
}

// save replaces the record in one step. After a crash, the file holds either
// the old or the new passkey, never half of one.
func (s Store) save(record Record) error {
	content, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode the passkey: %w", err)
	}
	if err := s.writeTemporary(content); err != nil {
		return fmt.Errorf("write the passkey: %w", err)
	}
	if err := s.folder.Rename(temporaryName, fileName); err != nil {
		return fmt.Errorf("replace the passkey: %w", err)
	}
	return s.syncFolder()
}

func (s Store) writeTemporary(content []byte) error {
	file, err := s.folder.OpenFile(temporaryName, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(content)
	return errors.Join(writeErr, file.Sync(), file.Close())
}

// syncFolder makes the rename itself survive a power cut.
func (s Store) syncFolder() error {
	folder, err := s.folder.Open(".")
	if err != nil {
		return fmt.Errorf("open the passkey folder: %w", err)
	}
	if err := errors.Join(folder.Sync(), folder.Close()); err != nil {
		return fmt.Errorf("save the passkey folder: %w", err)
	}
	return nil
}
