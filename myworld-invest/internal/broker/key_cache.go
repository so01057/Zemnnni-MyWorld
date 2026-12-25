package broker

import (
	"context"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

// DecryptedKey gives the user's active key with that id, with a plain app key and secret. It is
// false when there is no such key, it is someone else's, it is turned off, it is of a broker
// that is no longer called (see Registrable, such a key is not decrypted), or it does not
// decrypt. The dashboard reads the key of the realtime connection with it for every round, so
// that nothing kept between rounds holds an app key or secret.
func (s *KeyService) DecryptedKey(ctx context.Context, userID, keyID string) (Key, bool, error) {
	k, err := s.store.Find(ctx, keyID)
	if err != nil || k == nil || k.UserID != userID || k.UseYn != ids.Yes || !Registrable(k.BrokerCode) {
		return Key{}, false, err
	}
	plain, ok := s.decrypt(*k)
	return plain, ok, nil
}

// Leaving reads the active keys of a user who is about to be removed and gives back what drops
// everything the broker clients cached for them (tokens, account lists, last answers). Call it
// before the keys are deleted and run the result after: once the rows are gone, nothing says
// which pairs to forget. A key that was turned off dropped its cache then (see Delete).
func (s *KeyService) Leaving(ctx context.Context, userID string) (forget func(), err error) {
	keys, err := s.store.ActiveKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, k := range keys {
			s.forget(k)
		}
	}, nil
}
