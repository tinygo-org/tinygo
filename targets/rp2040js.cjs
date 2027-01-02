// Runs an RP2040 ELF file in rp2040js. Usage: node rp2040js.cjs firmware.elf
// RP2040_BOOTROM names an ELF file of the boot ROM, for programs that call ROM functions.
const fs = require("fs");
const { execSync } = require("child_process");

function loadRP2040JS() {
	try {
		return require("rp2040js");
	} catch (err) {
		if (err.code !== "MODULE_NOT_FOUND") throw err;
	}
	try {
		const root = execSync("npm root -g", { stdio: ["ignore", "pipe", "ignore"] }).toString().trim();
		return require(root + "/rp2040js");
	} catch (err) {
		console.error("rp2040js is not installed, run: npm install -g rp2040js");
		process.exit(1);
	}
}

// loadELF calls load with the physical address and contents of each segment.
function loadELF(path, load) {
	const b = fs.readFileSync(path);
	if (b.readUInt32BE(0) !== 0x7f454c46) throw new Error(path + " is not an ELF file");
	for (let i = 0, ph = b.readUInt32LE(28); i < b.readUInt16LE(44); i++, ph += 32) {
		const offset = b.readUInt32LE(ph + 4), size = b.readUInt32LE(ph + 16);
		if (b.readUInt32LE(ph) === 1 && size !== 0) load(b.readUInt32LE(ph + 12), b.subarray(offset, offset + size));
	}
}

const { RP2040 } = loadRP2040JS();
if (process.argv[2] === "--check") process.exit(0);
const mcu = new RP2040();
const core = mcu.core;

if (process.env.RP2040_BOOTROM) {
	const rom = new Uint8Array(0x4000);
	loadELF(process.env.RP2040_BOOTROM, (addr, data) => { if (addr < rom.length) rom.set(data, addr); });
	mcu.loadBootrom(new Uint32Array(rom.buffer));
}
loadELF(process.argv[2], (addr, data) => {
	if (addr >= 0x10000000 && addr < 0x11000000) mcu.flash.set(data, addr - 0x10000000);
});

// rp2040js logs accesses and opcodes that cause a HardFault on the RP2040.
let fault = false;
const ignore = () => {};
const faults = /invalid memory address|undefined address|not 32 bit aligned|not implemented yet/;
const check = (_, message) => {
	if (faults.test(message)) fault = true;
};
mcu.logger = { debug: ignore, info: ignore, warn: check, error: check };

let output = [];
function flush() {
	if (output.length !== 0) fs.writeSync(1, Buffer.from(output));
	output = [];
}
mcu.uart[0].onByte = (b) => output.push(b);

let exitCode = -1;
mcu.onBreak = (imm) => {
	// rp2040js also calls onBreak for UDF. Only BKPT 0xAB is a semihosting call.
	const bkpt = mcu.readUint16(core.PC - 2) === 0xbeab;
	if (bkpt && core.registers[0] === 0x18) {
		// SYS_EXIT with ADP_Stopped_ApplicationExit is a successful exit.
		exitCode = core.registers[1] === 0x20026 ? 0 : 1;
	} else {
		fault = true;
	}
};

// Start as the boot ROM does, at the second stage with the stack in SRAM5.
core.SP = 0x20041f00;
core.PC = 0x10000000;
while (exitCode < 0) {
	for (let i = 0; i < 20000 && exitCode < 0; i++) {
		if (core.waiting) {
			mcu.clock.tick(mcu.clock.nanosToNextAlarm || 1000);
			continue;
		}
		mcu.clock.tick(core.executeInstruction() * 1e9 / mcu.clkSys);
		if (fault) {
			fault = false;
			if (core.IPSR === 3) {
				flush();
				console.error("rp2040js: lockup, HardFault in the HardFault handler");
				process.exit(1);
			}
			core.exceptionEntry(3);
		}
	}
	flush();
}
process.exit(exitCode);
