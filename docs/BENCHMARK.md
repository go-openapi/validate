# Benchmark

Most sections measure the validation of the Kubernetes Swagger API. Later ones add smaller cases.

To run the benchmarks: `go test -run xxx -bench 'Spec|AgainstSchema' -benchtime 10x`

## v0.22.6: 60,000,000 allocs

```
goos: linux
goarch: amd64
pkg: github.com/go-openapi/validate
cpu: AMD Ryzen 7 5800X 8-Core Processor
Benchmark_KubernetesSpec/validating_kubernetes_API-16         	       1	8549863982 ns/op	7067424936 B/op	59583275 allocs/op
```

## After refact PR: minor but noticeable improvements: 25,000,000 allocs

```
go test -bench Spec
goos: linux
goarch: amd64
pkg: github.com/go-openapi/validate
cpu: AMD Ryzen 7 5800X 8-Core Processor
Benchmark_KubernetesSpec/validating_kubernetes_API-16         	       1	4064535557 ns/op	3379715592 B/op	25320330 allocs/op
```

## After reduce GC pressure PR: 17,000,000 allocs

```
goos: linux
goarch: amd64
pkg: github.com/go-openapi/validate
cpu: AMD Ryzen 7 5800X 8-Core Processor             
Benchmark_KubernetesSpec/validating_kubernetes_API-16         	       1	3758414145 ns/op	2593881496 B/op	17111373 allocs/op
```

## After optimization round commit 70dfb9e32ff8ef8f1f0c91d642ec0b915dc5c28b: 13,800,000 allocs

```
goos: linux
goarch: amd64
pkg: github.com/go-openapi/validate
cpu: AMD Ryzen 7 5800X 8-Core Processor             
Benchmark_KubernetesSpec/validating_kubernetes_API-16         	      12	2742959157 ns/op	2035168669 B/op	13790752 allocs/op
PASS
```

## v1.3.0: schemas are expanded once (#354)

| Benchmark | v1.2.3 | v1.3.0 | allocs, v1.2.3 | allocs, v1.3.0 |
|---|---|---|---|---|
| `Benchmark_KubernetesSpec` | 2,628 ms | 2,722 ms | 13,808,519 | 13,603,931 |
| `Benchmark_AgainstSchemaArray` | 62 ms | 66 ms | 190,437 | 190,414 |
| `Benchmark_PetstoreSpec` | 218 ms | 17 ms | 1,059,131 | 77,836 |
| `Benchmark_AgainstSchemaRecursive` | 387 ms | 6.0 ms | 1,653,750 | 26,848 |

- `Benchmark_PetstoreSpec` loads a small spec again before each validation. In v1.2.3, each spec validator expanded the
  Swagger 2.0 meta-schema. In v1.3.0, they share one expanded copy, which takes about 7 MB. The first validation in a
  process still pays for the expansion: the 17 ms do not include it, because `Benchmark_KubernetesSpec` ran first.
- `Benchmark_AgainstSchemaRecursive` validates nested objects against 5 definitions that all refer to one another.
  In v1.3.0, a validator expands each `$ref` once, and not for each value that reaches it. The gain grows with the
  number of definitions that refer to one another: with 3, it was less than 2x.
- `Benchmark_KubernetesSpec` allocates 1.5% less. The difference in time is within the noise: other runs gave v1.3.0 a 3% lead.
  This benchmark loads its document once, so v1.2.3 expanded the meta-schema for the first validation only.
- `Benchmark_AgainstSchemaArray` has no `$ref` to expand.

The petstore and recursive benchmarks are new in v1.3.0. They were copied to v1.2.3 to measure it. Both versions ran with
go1.27.5.

```
goos: linux
goarch: amd64
pkg: github.com/go-openapi/validate
cpu: AMD Ryzen 7 5800X 8-Core Processor
Benchmark_KubernetesSpec/validating_kubernetes_API-16         	      10	2721686549 ns/op	2009471196 B/op	13603931 allocs/op
Benchmark_AgainstSchemaArray-16                               	      10	  66277432 ns/op	 5425320 B/op	  190414 allocs/op
Benchmark_PetstoreSpec-16                                     	      10	  16943149 ns/op	 8959379 B/op	   77836 allocs/op
Benchmark_AgainstSchemaRecursive-16                           	      10	   5995716 ns/op	 2087925 B/op	   26848 allocs/op
```
