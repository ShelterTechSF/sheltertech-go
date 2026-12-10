package instructions

type recordingIndex struct {
	ids     []string
	records []interface{}
	err     error
}

func (i *recordingIndex) SaveObject(id string, record interface{}) error {
	i.ids = append(i.ids, id)
	i.records = append(i.records, record)
	return i.err
}
func (i *recordingIndex) DeleteObject(id string) error { i.ids = append(i.ids, id); return i.err }
