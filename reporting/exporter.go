package reporting

type Exporter interface {
	Export(rows []Row, columns []Column) ([]byte, error)
}
