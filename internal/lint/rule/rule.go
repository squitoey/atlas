package rule

type File struct {
	Path    string
	Src     []byte
	Symlink bool
}

type Finding struct {
	Path    string
	Line    int
	Rule    string
	Message string
}

type Rule interface {
	Check(f File) []Finding
}

type RepoRule interface {
	CheckRepo(files []File) []Finding
}
