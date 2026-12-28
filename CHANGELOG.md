# Changelog

## [0.2.0](https://github.com/thedavidweng/beli-cli/compare/v0.1.0...v0.2.0) (2026-12-28)


### Features

* add beli-cli for exporting Beli reviews, photos, and Google Maps review kits ([3f96ae9](https://github.com/thedavidweng/beli-cli/commit/3f96ae91871263a9ed23182c8916be8efcb4c983))
* expand beli-cli to full Beli app API surface with safety gates, docs, and logo ([8ad66bb](https://github.com/thedavidweng/beli-cli/commit/8ad66bb1424ad69335ced3ed45e91a87db0ff2de))
* **gmaps:** add experimental batch photo upload and auto-synced dashboard progress ([253d5a3](https://github.com/thedavidweng/beli-cli/commit/253d5a34e4e3b4991a08c92c3c99d9a0ffee8b34))
* **gmaps:** restyle review helper dashboard with Beli score rings ([88e86e3](https://github.com/thedavidweng/beli-cli/commit/88e86e39d7932a8eeb9b43ef8887e6c6106457fb))


### Bug Fixes

* **gmaps:** default to Google Maps place page for adding food photos and add caption copy buttons ([6df784f](https://github.com/thedavidweng/beli-cli/commit/6df784f28ed953c2c0625926ca1cdd7661a1975f))
* **test:** skip POSIX 0600 mode check on Windows ([da18687](https://github.com/thedavidweng/beli-cli/commit/da18687acf3e7fc054efc205a6869a28cd186f63))


### Performance

* **beli:** unify transport and trim pagination allocations ([#14](https://github.com/thedavidweng/beli-cli/issues/14)) ([91356b8](https://github.com/thedavidweng/beli-cli/commit/91356b81223da1df9b1807519fc20107dec10b5b))
* **cli:** streamline table rendering and fanout orchestration ([#15](https://github.com/thedavidweng/beli-cli/issues/15)) ([1e284f9](https://github.com/thedavidweng/beli-cli/commit/1e284f9efd741183e9d358d258b34eaee4f9899d))
* **export:** staged fetch plan, indexed assembly, static helper render ([#9](https://github.com/thedavidweng/beli-cli/issues/9)) ([3b29929](https://github.com/thedavidweng/beli-cli/commit/3b299294c8b6333378573db8a436067e33c9801b))
* **export:** stream helper output and reduce allocations ([#17](https://github.com/thedavidweng/beli-cli/issues/17)) ([d4d5900](https://github.com/thedavidweng/beli-cli/commit/d4d5900839db34e23805386951094230431a263f))
* **gmaps:** use zero-copy queues and adaptive polling ([5a952f3](https://github.com/thedavidweng/beli-cli/commit/5a952f34cc580a2ec5c98e418bfdcbafa83d0e28))
* parallelize beli reads and stream uploads ([#10](https://github.com/thedavidweng/beli-cli/issues/10)) ([8aef0d8](https://github.com/thedavidweng/beli-cli/commit/8aef0d8c50e73efd272fc053a9971f8111d7ee13))
* trim upload, audit, and JWT allocations ([#16](https://github.com/thedavidweng/beli-cli/issues/16)) ([fb40528](https://github.com/thedavidweng/beli-cli/commit/fb405284fcfc9656195c65caa65b378426547513))


### Refactoring

* **export:** parallelize and stream export pipeline ([#4](https://github.com/thedavidweng/beli-cli/issues/4)) ([26ef90a](https://github.com/thedavidweng/beli-cli/commit/26ef90aa56605605e8d2e6930b5dd0690e3a4568))
* extract app shell, typed table views, reverse-chunked audit tail reader ([#8](https://github.com/thedavidweng/beli-cli/issues/8)) ([11c1f4b](https://github.com/thedavidweng/beli-cli/commit/11c1f4b1ea2a44dbd25036fc17f1d466918fa42d))
* **gmaps:** decompose upload orchestration ([bbc00a6](https://github.com/thedavidweng/beli-cli/commit/bbc00a6c0e13966989f8f74d056a48d1a696545e))
* split beli endpoints and speed up client ([#5](https://github.com/thedavidweng/beli-cli/issues/5)) ([d1d22b0](https://github.com/thedavidweng/beli-cli/commit/d1d22b0c9ab3ba7d99d7361b01159e1e6b7991cb))


### Documentation

* **agents:** trim always-loaded context and cap its size ([#13](https://github.com/thedavidweng/beli-cli/issues/13)) ([9ec0bfe](https://github.com/thedavidweng/beli-cli/commit/9ec0bfe8126de947ef07382cc8eb7e050cfaf066))
