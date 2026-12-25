# Changelog

## [0.12.0](https://github.com/Teagan42/Metricule/compare/v0.11.0...v0.12.0) (2026-12-25)


### Features

* **source:** accept constant http values to reproduce varken arr hashes ([#56](https://github.com/Teagan42/Metricule/issues/56)) ([735cdee](https://github.com/Teagan42/Metricule/commit/735cdee652cf4ec04ecf674364c93f09c90bdae8))

## [0.11.0](https://github.com/Teagan42/Metricule/compare/v0.10.1...v0.11.0) (2026-12-22)


### Features

* **examples:** download metricule at startup in the entrypoint wrapper ([#54](https://github.com/Teagan42/Metricule/issues/54)) ([8031784](https://github.com/Teagan42/Metricule/commit/8031784fc5270949c8d7851fb5527882c04adf2d))
* **examples:** publish tautulli and seerr images with metricule built in ([#52](https://github.com/Teagan42/Metricule/issues/52)) ([3982ca0](https://github.com/Teagan42/Metricule/commit/3982ca07c04923c0e242ca24e5fe1348032bfab6))
* **source:** enrich result rows with per-row http lookups ([#55](https://github.com/Teagan42/Metricule/issues/55)) ([7f49b9b](https://github.com/Teagan42/Metricule/commit/7f49b9bd6839a8cfe9f64365a658068a796fd866))

## [0.10.1](https://github.com/Teagan42/Metricule/compare/v0.10.0...v0.10.1) (2026-11-15)


### Bug Fixes

* **source:** commit successful read-only collection transactions ([#50](https://github.com/Teagan42/Metricule/issues/50)) ([7138bcf](https://github.com/Teagan42/Metricule/commit/7138bcf8a1ed498338754f74ddb826870c743ffa))

## [0.10.0](https://github.com/Teagan42/Metricule/compare/v0.9.1...v0.10.0) (2026-11-15)


### Features

* **config:** load configuration from multiple files and directories ([#48](https://github.com/Teagan42/Metricule/issues/48)) ([2f18a5c](https://github.com/Teagan42/Metricule/commit/2f18a5c9676482e9b5198dcf297bc9fddb5ac119))


### Documentation

* correct status claims left behind by M1 through M5 ([#45](https://github.com/Teagan42/Metricule/issues/45)) ([3377843](https://github.com/Teagan42/Metricule/commit/3377843b9e47f778e793a1427666e66c06905259))

## [0.9.1](https://github.com/Teagan42/Metricule/compare/v0.9.0...v0.9.1) (2026-11-15)


### Documentation

* **examples:** add sonarr and radarr examples driven by postgres triggers ([#46](https://github.com/Teagan42/Metricule/issues/46)) ([b559624](https://github.com/Teagan42/Metricule/commit/b55962497210306dfde63b0961baf4fb8e927be6))

## [0.9.0](https://github.com/Teagan42/Metricule/compare/v0.8.0...v0.9.0) (2026-11-07)


### Features

* **source/httpjson:** authenticate with an API key header and replace Varken for Sonarr and Radarr ([#42](https://github.com/Teagan42/Metricule/issues/42)) ([802b525](https://github.com/Teagan42/Metricule/commit/802b525bcf76db06b3c9832154bed11e61ba04ea))


### Bug Fixes

* **ci:** floor the local toolchain at the patched Go 1.27.3 ([#43](https://github.com/Teagan42/Metricule/issues/43)) ([1685aa0](https://github.com/Teagan42/Metricule/commit/1685aa0782abdbb84c5f97a0716c9f78a8f20531))

## [0.8.0](https://github.com/Teagan42/Metricule/compare/v0.7.0...v0.8.0) (2026-10-28)


### Features

* **histogram:** expose persisted cumulative buckets ([#40](https://github.com/Teagan42/Metricule/issues/40)) ([1ddcc6b](https://github.com/Teagan42/Metricule/commit/1ddcc6bc4d46a2618dee20092de6dbbe3231771f))

## [0.7.0](https://github.com/Teagan42/Metricule/compare/v0.6.0...v0.7.0) (2026-10-28)


### Features

* **runtime:** reload configuration on SIGHUP ([#38](https://github.com/Teagan42/Metricule/issues/38)) ([60d1d9b](https://github.com/Teagan42/Metricule/commit/60d1d9b05d3c89fd2d5f856ec719c569cefdb25a))

## [0.6.0](https://github.com/Teagan42/Metricule/compare/v0.5.1...v0.6.0) (2026-10-28)


### Features

* **mysql:** add the MySQL source adapter ([#36](https://github.com/Teagan42/Metricule/issues/36)) ([d6cf464](https://github.com/Teagan42/Metricule/commit/d6cf4647383264e47a8c9af86b912117dced05c6))

## [0.5.1](https://github.com/Teagan42/Metricule/compare/v0.5.0...v0.5.1) (2026-10-28)


### Documentation

* **examples:** add production Compose stacks ([#33](https://github.com/Teagan42/Metricule/issues/33)) ([ecf4e65](https://github.com/Teagan42/Metricule/commit/ecf4e653dc0e1236bceed9d0a1a4cad1aa82c261))
* **m4:** record release readiness evidence ([#35](https://github.com/Teagan42/Metricule/issues/35)) ([9f8456c](https://github.com/Teagan42/Metricule/commit/9f8456ce2f9b0b13d7f28aa9646d3dd403a0c154))

## [0.5.0](https://github.com/Teagan42/Metricule/compare/v0.4.0...v0.5.0) (2026-10-27)


### Features

* **triggers:** implement managed PostgreSQL notification triggers ([#29](https://github.com/Teagan42/Metricule/issues/29)) ([c8f0fc2](https://github.com/Teagan42/Metricule/commit/c8f0fc290aad9afed62994248adfb84c1319388e))

## [0.4.0](https://github.com/Teagan42/Metricule/compare/v0.3.0...v0.4.0) (2026-10-27)


### Features

* **runtime:** add the M2 watch supervisor ([#23](https://github.com/Teagan42/Metricule/issues/23)) ([a1c6676](https://github.com/Teagan42/Metricule/commit/a1c66763ae93eec561961a177d873c047816fd5e))
* **source/postgres:** listen for change notifications ([#26](https://github.com/Teagan42/Metricule/issues/26)) ([a5c7055](https://github.com/Teagan42/Metricule/commit/a5c70550366486e8334dd994baac92488e2e5deb))
* **source/sqlite:** observe change with PRAGMA data_version ([#25](https://github.com/Teagan42/Metricule/issues/25)) ([a96a9c1](https://github.com/Teagan42/Metricule/commit/a96a9c13738b0d634fd4ce587040de14a134fb52))


### Bug Fixes

* **ci:** attach only release artifacts to the release ([#27](https://github.com/Teagan42/Metricule/issues/27)) ([4568e03](https://github.com/Teagan42/Metricule/commit/4568e03ee5dbf06213237eb229607ddf82acbf09))
* **source:** stop advertising unimplemented change observation ([#20](https://github.com/Teagan42/Metricule/issues/20)) ([6a47c1b](https://github.com/Teagan42/Metricule/commit/6a47c1bb95e742b8861fa20a9a0569cc1228660d))


### Documentation

* align status with the M1 release ([#19](https://github.com/Teagan42/Metricule/issues/19)) ([c7154e7](https://github.com/Teagan42/Metricule/commit/c7154e7cbc1acb6d26f73cf110749f2a58595adf))

## [0.3.0](https://github.com/Teagan42/Metricule/compare/v0.2.0...v0.3.0) (2026-10-27)


### Features

* **collect:** attribute retries to the retry trigger ([#17](https://github.com/Teagan42/Metricule/issues/17)) ([b74d271](https://github.com/Teagan42/Metricule/commit/b74d27109fbad5dde4fb501e56c3726dfa353a0a))
* **runtime:** wire collection to the exporter ([#16](https://github.com/Teagan42/Metricule/issues/16)) ([65ed9bf](https://github.com/Teagan42/Metricule/commit/65ed9bf07def14a68596a2af222a191c7265c464))

## [0.2.0](https://github.com/Teagan42/Metricule/compare/v0.1.0...v0.2.0) (2026-10-22)


### Features

* **postgres:** add postgresql source adapter ([#11](https://github.com/Teagan42/Metricule/issues/11)) ([6705028](https://github.com/Teagan42/Metricule/commit/67050286ae6161fe2b81bffb4d65098b964342dc))
* **source:** add adapter error classification and diagnostics contracts ([#13](https://github.com/Teagan42/Metricule/issues/13)) ([91c0697](https://github.com/Teagan42/Metricule/commit/91c069765f33443f262579d97cb5c2d18142510f))


### Documentation

* record v0.1 limitations ([#14](https://github.com/Teagan42/Metricule/issues/14)) ([9f01095](https://github.com/Teagan42/Metricule/commit/9f0109531d6f441081d8bf9f4fcb67c06aba7c21))

## 0.1.0 (2026-10-22)


### Features

* add repository scaffold, shared contracts, and configuration ([#1](https://github.com/Teagan42/Metricule/issues/1)) ([15c8efe](https://github.com/Teagan42/Metricule/commit/15c8efe86f2bdce1b161445bd97c84f2ac4aefe9))
* **collect:** add collection scheduler and snapshot store ([#8](https://github.com/Teagan42/Metricule/issues/8)) ([7da61aa](https://github.com/Teagan42/Metricule/commit/7da61aa2e916d1ac42a7a745419fab51e5f866e7))
* **httpjson:** add http json source adapter ([#5](https://github.com/Teagan42/Metricule/issues/5)) ([32f4cfa](https://github.com/Teagan42/Metricule/commit/32f4cfaa25d9b077d9b335717b142e0403618411))
* **mapping:** add mapping engine and prometheus exporter ([#6](https://github.com/Teagan42/Metricule/issues/6)) ([ceb44ef](https://github.com/Teagan42/Metricule/commit/ceb44efad9509a9c9b005f5d5c0a16ad170c2cf9))
* **source:** let document adapters resolve selectors ([#4](https://github.com/Teagan42/Metricule/issues/4)) ([4daab15](https://github.com/Teagan42/Metricule/commit/4daab15cd5514630b79c49c2b198383d6d5876e0))
* **sqlite:** add read-only sqlite source adapter ([#9](https://github.com/Teagan42/Metricule/issues/9)) ([fbdefb7](https://github.com/Teagan42/Metricule/commit/fbdefb7b0f40b0a305908d8acd5144d345f9da18))


### Bug Fixes

* **config:** reject an explicit zero instead of defaulting it ([#10](https://github.com/Teagan42/Metricule/issues/10)) ([42081e9](https://github.com/Teagan42/Metricule/commit/42081e972677bc2ca5f5544b5157305cc609ced8))
* pin the first release to 0.1.0 instead of 1.0.0 ([#2](https://github.com/Teagan42/Metricule/issues/2)) ([a713180](https://github.com/Teagan42/Metricule/commit/a713180153d2df7c26887b92932f740f61604831))


### Documentation

* add binding agent coordination rules ([16858ad](https://github.com/Teagan42/Metricule/commit/16858ad8cc8c68743dd44abb281de7fcd7fd91aa))
* add implementation handoff specification ([28b62da](https://github.com/Teagan42/Metricule/commit/28b62dab3d7da385a4c502a24fd1b9fdb455b70f))
