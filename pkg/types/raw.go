package types

import "encoding/json"

// The read types keep the object exactly as the API sent it. -o json and
// -o yaml print that object, so no field is lost and new API fields appear
// without a CLI change; the typed fields serve the table and the commands.
// A value built in code (no raw object) encodes from its typed fields.

func decodeKeeping(data []byte, v any, raw *json.RawMessage) error {
	if err := json.Unmarshal(data, v); err != nil {
		return err
	}
	*raw = append(json.RawMessage(nil), data...)
	return nil
}

func encodeKept(raw json.RawMessage, v any) ([]byte, error) {
	if raw != nil {
		return raw, nil
	}
	return json.Marshal(v)
}

func (u *User) UnmarshalJSON(b []byte) error {
	type plain User
	return decodeKeeping(b, (*plain)(u), &u.raw)
}
func (u User) MarshalJSON() ([]byte, error) { type plain User; return encodeKept(u.raw, plain(u)) }

func (s *Space) UnmarshalJSON(b []byte) error {
	type plain Space
	return decodeKeeping(b, (*plain)(s), &s.raw)
}
func (s Space) MarshalJSON() ([]byte, error) { type plain Space; return encodeKept(s.raw, plain(s)) }

func (s *Stack) UnmarshalJSON(b []byte) error {
	type plain Stack
	return decodeKeeping(b, (*plain)(s), &s.raw)
}
func (s Stack) MarshalJSON() ([]byte, error) { type plain Stack; return encodeKept(s.raw, plain(s)) }

func (u *StackSourceUpdate) UnmarshalJSON(b []byte) error {
	type plain StackSourceUpdate
	return decodeKeeping(b, (*plain)(u), &u.raw)
}
func (u StackSourceUpdate) MarshalJSON() ([]byte, error) {
	type plain StackSourceUpdate
	return encodeKept(u.raw, plain(u))
}

func (b *Bundle) UnmarshalJSON(d []byte) error {
	type plain Bundle
	return decodeKeeping(d, (*plain)(b), &b.raw)
}
func (b Bundle) MarshalJSON() ([]byte, error) { type plain Bundle; return encodeKept(b.raw, plain(b)) }

func (r *Run) UnmarshalJSON(b []byte) error {
	type plain Run
	return decodeKeeping(b, (*plain)(r), &r.raw)
}
func (r Run) MarshalJSON() ([]byte, error) { type plain Run; return encodeKept(r.raw, plain(r)) }

func (s *StackBundle) UnmarshalJSON(b []byte) error {
	type plain StackBundle
	return decodeKeeping(b, (*plain)(s), &s.raw)
}
func (s StackBundle) MarshalJSON() ([]byte, error) {
	type plain StackBundle
	return encodeKept(s.raw, plain(s))
}

func (r *VCSRepository) UnmarshalJSON(b []byte) error {
	type plain VCSRepository
	return decodeKeeping(b, (*plain)(r), &r.raw)
}
func (r VCSRepository) MarshalJSON() ([]byte, error) {
	type plain VCSRepository
	return encodeKept(r.raw, plain(r))
}

func (p *WorkerPool) UnmarshalJSON(b []byte) error {
	type plain WorkerPool
	return decodeKeeping(b, (*plain)(p), &p.raw)
}
func (p WorkerPool) MarshalJSON() ([]byte, error) {
	type plain WorkerPool
	return encodeKept(p.raw, plain(p))
}

func (i *CloudIntegration) UnmarshalJSON(b []byte) error {
	type plain CloudIntegration
	return decodeKeeping(b, (*plain)(i), &i.raw)
}
func (i CloudIntegration) MarshalJSON() ([]byte, error) {
	type plain CloudIntegration
	return encodeKept(i.raw, plain(i))
}

func (a *CloudAttachment) UnmarshalJSON(b []byte) error {
	type plain CloudAttachment
	return decodeKeeping(b, (*plain)(a), &a.raw)
}
func (a CloudAttachment) MarshalJSON() ([]byte, error) {
	type plain CloudAttachment
	return encodeKept(a.raw, plain(a))
}
