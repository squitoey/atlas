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
	Notice  bool
	Skipped bool
}

type Rule interface {
	Check(f File) []Finding
}

type RepoRule interface {
	CheckRepo(files []File) []Finding
}
