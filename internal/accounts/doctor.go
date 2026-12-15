package accounts

import (
	"fmt"
	"sort"
)

// DoctorAccounts inspects all 4 credential stores and reports any identity conflicts.
func (m *Manager) DoctorAccounts() (*DoctorReport, error) {
	st, err := m.CaptureLiveStateWithErrors()
	if err != nil {
		return nil, fmt.Errorf("capture live state for doctor: %w", err)
	}
	identities, _, _, _ := inspectLiveState(st)

	unifiedActive := hasAuthoritativeUnifiedSession(identities)
	emails := make(map[string]bool)
	fps := make(map[string]bool)
	for _, id := range identities {
		if unifiedActive && id.Store == "keyring" {
			continue
		}
		if id.Email != "" {
			emails[id.Email] = true
		}
		// Only compare fingerprints across stores that actually hold a usable token.
		if id.HasToken && id.Fingerprint != "" && id.Store != "app_storage" {
			fps[id.Fingerprint] = true
		}
	}

	var conflicts []string
	if len(emails) > 1 {
		list := sortedKeys(emails)
		conflicts = append(conflicts, fmt.Sprintf("multiple emails across stores: %v", list))
	}
	// Distinct OAuth clients (CLI vs Desktop) may hold different refresh tokens for the same email;
	// treat differing fingerprints as a conflict only when emails are missing or disagree.
	if len(fps) > 1 && len(emails) != 1 {
		conflicts = append(conflicts, fmt.Sprintf("multiple token fingerprints across stores (%d distinct)", len(fps)))
	}

	return &DoctorReport{
		Healthy:    len(conflicts) == 0,
		Conflicts:  conflicts,
		Identities: identities,
	}, nil
}

func inspectLiveState(st LiveState) (identities []StoreIdentity, primaryEmail, primaryFP, source string) {
	if st.UnifiedKeyring != "" {
		email := ExtractEmail(st.UnifiedKeyring)
		fp := TokenFingerprint(st.UnifiedKeyring)
		has := HasUsableToken(st.UnifiedKeyring)
		identities = append(identities, StoreIdentity{
			Store:       "keyring:unified",
			Email:       email,
			Fingerprint: fp,
			HasToken:    has,
		})
		if has {
			if primaryEmail == "" && email != "" {
				primaryEmail = email
				source = "keyring:unified"
			}
			if primaryFP == "" && fp != "" {
				primaryFP = fp
				if source == "" {
					source = "keyring:unified"
				}
			}
		}
	}

	if st.Keyring != "" {
		email := ExtractEmail(st.Keyring)
		fp := TokenFingerprint(st.Keyring)
		has := HasUsableToken(st.Keyring)
		identities = append(identities, StoreIdentity{
			Store:       "keyring",
			Email:       email,
			Fingerprint: fp,
			HasToken:    has,
		})
		if has {
			if primaryEmail == "" && email != "" {
				primaryEmail = email
				source = "keyring"
			}
			if primaryFP == "" && fp != "" {
				primaryFP = fp
				if source == "" {
					source = "keyring"
				}
			}
		}
	}

	fileKeys := make([]string, 0, len(st.Files))
	for k := range st.Files {
		fileKeys = append(fileKeys, k)
	}
	sort.Strings(fileKeys)
	for _, name := range fileKeys {
		raw := st.Files[name]
		email := ExtractEmail(raw)
		fp := TokenFingerprint(raw)
		has := HasUsableToken(raw)
		identities = append(identities, StoreIdentity{
			Store:       "file:" + name,
			Email:       email,
			Fingerprint: fp,
			HasToken:    has,
		})
		if has {
			if primaryEmail == "" && email != "" {
				primaryEmail = email
				if source == "" {
					source = "file:" + name
				}
			}
			if primaryFP == "" && fp != "" {
				primaryFP = fp
				if source == "" {
					source = "file:" + name
				}
			}
		}
	}

	dbPaths := make([]string, 0, len(st.DBs))
	for p := range st.DBs {
		dbPaths = append(dbPaths, p)
	}
	sort.Strings(dbPaths)
	for _, dbPath := range dbPaths {
		kvs := st.DBs[dbPath]
		for _, k := range DBAuthKeys {
			raw, ok := kvs[k]
			if !ok || raw == "" {
				continue
			}
			email := ExtractEmail(raw)
			fp := TokenFingerprint(raw)
			has := HasUsableToken(raw)
			identities = append(identities, StoreIdentity{
				Store:       "sqlite:" + k,
				Path:        dbPath,
				Email:       email,
				Fingerprint: fp,
				HasToken:    has,
			})
			if has {
				if primaryEmail == "" && email != "" {
					primaryEmail = email
					if source == "" {
						source = "sqlite:" + k
					}
				}
				if primaryFP == "" && fp != "" {
					primaryFP = fp
					if source == "" {
						source = "sqlite:" + k
					}
				}
			}
		}
	}

	appPaths := make([]string, 0, len(st.AppStorage))
	for p := range st.AppStorage {
		appPaths = append(appPaths, p)
	}
	sort.Strings(appPaths)
	for _, appPath := range appPaths {
		kvs := st.AppStorage[appPath]
		if v, ok := kvs["agy.onboarding.lastLoginUsername"].(string); ok && IsValidEmail(v) {
			email := NormalizeEmail(v)
			identities = append(identities, StoreIdentity{
				Store: "app_storage",
				Path:  appPath,
				Email: email,
			})
			if primaryEmail == "" {
				primaryEmail = email
			}
		}
	}

	return identities, primaryEmail, primaryFP, source
}

func checkSessionEmails(identities []StoreIdentity, email string) error {
	unifiedActive := hasAuthoritativeUnifiedSession(identities)
	for _, id := range identities {
		if unifiedActive && id.Store == "keyring" {
			continue
		}
		if email != "" && id.Email != "" && id.Email != email {
			return fmt.Errorf("store %s has conflicting email %q (want %q)", id.Store, id.Email, email)
		}
	}
	return nil
}

func checkKnownTokenOwners(identities []StoreIdentity, email string, profiles []*Profile) error {
	unifiedActive := hasAuthoritativeUnifiedSession(identities)
	opaqueTokens := make(map[string]string)
	for _, id := range identities {
		if unifiedActive && id.Store == "keyring" {
			continue
		}
		if id.HasToken && id.Email == "" {
			opaqueTokens[id.Fingerprint] = id.Store
		}
	}
	for _, p := range profiles {
		store, known := opaqueTokens[p.Fingerprint]
		owner := NormalizeEmail(p.Email)
		if !known || owner == "" {
			continue
		}
		if email != "" && owner != email {
			return fmt.Errorf("store %s has a sign-in token from another saved account", store)
		}
		email = owner
	}
	return nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
