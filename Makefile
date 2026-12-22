# Keep development bundles out of Spotlight alongside the installed app.
APP ?= build/Products.noindex/Menvia.app
.PHONY: app run test smoke verify ui uitest live check-tray package
LICENSE_PUBLIC_KEY ?=
export PURCHASE_URL PURCHASE_PRICE
VERSION = $(shell plutil -extract CFBundleShortVersionString raw Info.plist)
MACOS_MIN = $(shell plutil -extract LSMinimumSystemVersion raw Info.plist)

frontend/node_modules/.menvia: frontend/package.json frontend/package-lock.json
	cd frontend && npm ci --no-fund --no-audit
	touch $@
frontend/dist/index.html: Info.plist frontend/node_modules/.menvia frontend/build.mjs frontend/tsconfig.json $(wildcard frontend/src/* brand/*.svg)
	cd frontend && npm run build
ui: frontend/dist/index.html
app: ui
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	@if [ -n "$(LICENSE_PUBLIC_KEY)" ]; then printf '%s' "$(LICENSE_PUBLIC_KEY)" | grep -Eq '^[0-9a-fA-F]{64}$$' || { echo "Expected a 64-character hexadecimal public key"; exit 1; }; fi
	@if [ -n "$$PURCHASE_URL$$PURCHASE_PRICE" ]; then \
		test -n "$(LICENSE_PUBLIC_KEY)" && \
		node -e 'const {PURCHASE_URL:u,PURCHASE_PRICE:p}=process.env; const x=new URL(u); if(x.protocol!=="https:" || x.username || x.password || !p?.trim() || p.length>64 || /[\x00-\x1f\x27]/.test(u+p) || /\s/.test(u)) process.exit(1)' || \
		{ echo "Store builds require LICENSE_PUBLIC_KEY, an HTTPS PURCHASE_URL and a PURCHASE_PRICE label"; exit 1; }; \
	fi
	MACOSX_DEPLOYMENT_TARGET="$(MACOS_MIN)" CGO_ENABLED=1 go build -trimpath -ldflags="-s -w -extldflags=-mmacosx-version-min=$(MACOS_MIN) $(if $(LICENSE_PUBLIC_KEY),-X main.licensePublicKey=$(LICENSE_PUBLIC_KEY) -X 'main.purchaseURL=$$PURCHASE_URL' -X 'main.purchasePrice=$$PURCHASE_PRICE')" -o "$(APP)/Contents/MacOS/Menvia" .
	cp Info.plist "$(APP)/Contents/"
	cp brand/Menvia.icns "$(APP)/Contents/Resources/"
	mkdir -p "$(APP)/Contents/Resources/licenses"
	install -m 0644 licenses/*.txt "$(APP)/Contents/Resources/licenses/"
	plutil -lint "$(APP)/Contents/Info.plist" locales/*.lproj/InfoPlist.strings
	cp -R locales/*.lproj "$(APP)/Contents/Resources/"
	codesign --force --sign - "$(APP)"
	codesign --verify --deep --strict "$(APP)"
package: app
	mkdir -p build/Products.noindex
	ditto -c -k --keepParent "$(APP)" "build/Products.noindex/Menvia-$(VERSION).zip"
	unzip -tq "build/Products.noindex/Menvia-$(VERSION).zip"
run: APP = build/Development.noindex/Menvia.app
run: app
	open -n -W "$(APP)" --args --window
test: ui
	go test -race ./...
	go vet ./...
smoke: ui
	go run -tags smoke .
uitest: ui
	cd frontend && npm test
live: ui
	bash tests/native/test.sh
verify: test smoke uitest app

# Opt-in. Exercises the installed app in the foreground, then dismisses it.
check-tray:
	mkdir -p build
	clang -fobjc-arc -framework Cocoa -framework ApplicationServices tests/native/check-tray.m -o build/check-tray
	build/check-tray
