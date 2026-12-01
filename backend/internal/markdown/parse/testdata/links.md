# Links

An [inline link](other.md#intro "title") and a [spaced](<My Doc.md> "t") one, plus [encoded](docs/a%20b.md?raw=1#top),
[root](/README.md), [up](../../outside.md), [external](https://example.com/x), [mail](mailto:a@b.co) and [self](#links).

A [reference link][ref], a [collapsed][] one, a [shortcut] one and an image ![alt text](img/pic.png).

<https://autolink.example/a> and bare https://bare.example/b and www.bare.example plus <me@example.com>.

Raw <a href="guide.md#x">html anchor</a> and <img src='pics/p.png' alt="p"> and <a name="only-name">no href</a>.

<div>
<!-- <a href="commented.md"> -->
<a href="block.md">in a block</a>
</div>

Wiki [[Some Page]] and [[Other#Heading|shown]] and [[#Here]], footnote[^n].

This guide replaces [the old one](old.md). The [new one](new.md) is fine. Is it [obsolete.md](x.md)? See docs/deprecated.md.

Mentions: `src/app/main.go`, `Makefile`, `go.mod`, `parse_packet_v2()`, `CanFrame.decode`, `Pkg::run`,
`make test`, `npm run build`, `go`, `see here`, `https://code.example/c`, `main.go:42:7` and `a b/c`.
Prose mentions docs/design.md, (README.md), tcp/ip, and/or, Node.js, snake_case_file.py and e.g. this.

```bash
$ make lint
# a comment
swift test --filter X \
  --parallel
echo hi
cd x && npm test
```

```go
make nothing
```

```
go build ./...
```

[ref]: refs/target.md#sec
[collapsed]: collapsed.md
[shortcut]: shortcut.md

[^n]: Footnote text with [link](fn.md).
