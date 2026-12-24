# swaggerui

Serves Swagger UI for one OpenAPI spec, embedded in the binary. `Handler` in `swaggerui.go` shows how to mount it.

## Vendored files

These files in `assets/` come unchanged from the npm package [`swagger-ui-dist`](https://www.npmjs.com/package/swagger-ui-dist) **5.36.0** (Apache-2.0):

- `swagger-ui.css`
- `swagger-ui-bundle.js`
- `swagger-ui-bundle.js.LICENSE.txt`
- `LICENSE`
- `NOTICE`

Tarball integrity: `sha512-Lt6/Kb0gXmLdiabLhvso4VdJP9V7qJWB0zh0gzeXUV3+CMOTzMmvpJRSXN7EAjfwixwmoi9ezDbLHiexC7lA9A==`

`index.html` in the same folder is ours, and `init.js` is built by `Handler`. The folder isn't named `dist`, which `.gitignore` excludes.

## Update

Run these in an empty temporary folder, with the new version:

```sh
npm view swagger-ui-dist@<version> dist.integrity
npm pack swagger-ui-dist@<version>
echo "sha512-$(openssl dgst -sha512 -binary swagger-ui-dist-<version>.tgz | base64 -w0)"
tar -xzf swagger-ui-dist-<version>.tgz
```

1. Check that the printed hash equals `dist.integrity`.
2. Copy the files listed above from `package/` to `assets/`.
3. Change the version and the integrity hash in this file.
4. Run `go test ./internal/platform/swaggerui/`, then open the UI in a browser and check that it loads with no errors in the console.
