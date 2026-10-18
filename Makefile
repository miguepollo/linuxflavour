.PHONY: phase1 tools installer install measure

phase1: tools installer install measure

tools:
	python3 scripts/bootstrap-host-tools.py

installer:
	bash scripts/prepare-installer.sh

install:
	bash scripts/install-reference-vm.sh

measure:
	bash scripts/measure-headless.sh
