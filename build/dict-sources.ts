/**
 * External dictionary sources, pinned in data/dicts.lock and downloaded into .cache/dicts/<name>/ (never committed).
 *
 *  - url sources (ancient-buddhist-texts.net): pinned by sha256; --dicts-latest accepts a changed file and moves the pin
 *  - github sources: pinned by commit; --dicts-latest moves the pin to the branch head when the file changed there
 *    (sc-data has commits most days, rarely to the dictionary: a new commit with the same file is no change)
 *  - github release assets (repo + release tag + asset): pinned by tag and sha256; --dicts-latest moves the pin to the
 *    latest release when its asset of that name changed
 * .tar.zst files are unpacked next to the download, .zst files are decompressed next to it. Writes `dicts_changed` to $GITHUB_OUTPUT.
 */
import { createHash } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'

export interface DictSource {
  url?: string
  repo?: string; commit?: string; path?: string
  /** a github release asset of repo */
  release?: string; asset?: string
  sha256?: string
  /** not published any more (since when, why): a copy in the cache is used, without one the source is left out (build:dict
   *  then fails, only the fixture is built without it) */
  withdrawn?: string
  desc: string
}
export type DictLock = Record<string, DictSource>

const read = (f: string) => (fs.existsSync(f) ? fs.readFileSync(f, 'utf8').trim() : '')
const sha256 = (f: string) => createHash('sha256').update(fs.readFileSync(f)).digest('hex')
export const sourceUrl = (s: DictSource) => s.url
  ?? (s.release ? `https://github.com/${s.repo}/releases/download/${s.release}/${s.asset}` : `https://raw.githubusercontent.com/${s.repo}/${s.commit}/${s.path}`)
export const sourceFile = (cacheDir: string, name: string, s: DictSource) => path.join(cacheDir, name, path.basename(s.url ?? s.asset ?? s.path!))
/** the file an importer reads: a .zst download decompressed (a .tar.zst is unpacked into its own files) */
export const unpackedFile = (cacheDir: string, name: string, s: DictSource) => sourceFile(cacheDir, name, s).replace(/(?<!\.tar)\.zst$/, '')

export function readDictLock(file: string): DictLock {
  return JSON.parse(read(file) || '{}') as DictLock
}

function headCommit(repo: string): string {
  return execFileSync('git', ['ls-remote', `https://github.com/${repo}.git`, 'HEAD'], { encoding: 'utf8' }).split('\t')[0]
}

function latestRelease(repo: string): string {
  const json = execFileSync('curl', ['-sSfL', '-A', 'tipitaka.app', `https://api.github.com/repos/${repo}/releases/latest`], { encoding: 'utf8' })
  return (JSON.parse(json) as { tag_name: string }).tag_name
}

function unpack(file: string) {
  if (file.endsWith('.tar.zst')) execFileSync('tar', ['--zstd', '-xf', path.basename(file)], { cwd: path.dirname(file), stdio: 'inherit' })
  else if (file.endsWith('.zst')) execFileSync('zstd', ['-dqf', file, '-o', file.slice(0, -4)], { stdio: 'inherit' })
}

function download(url: string, file: string) {
  fs.mkdirSync(path.dirname(file), { recursive: true })
  console.log(`downloading ${url}`)
  execFileSync('curl', ['-sSfL', '-A', 'tipitaka.app', '-o', file + '.part', url], { stdio: 'inherit' })
  fs.renameSync(file + '.part', file)
}

/** downloads (and with latest: re-pins) every source of the lock; returns whether a pin moved */
export function syncDicts(lockFile: string, cacheDir: string, latest: boolean, output: (k: string, v: string) => void = () => {}): boolean {
  const lock = readDictLock(lockFile)
  let changed = false
  for (const [name, s] of Object.entries(lock)) {
    if (s.withdrawn) {
      const f = sourceFile(cacheDir, name, s)
      if (fs.existsSync(f) && sha256(f) !== s.sha256) throw new Error(`${name}: ${f} is not the pinned file`)
      console.log(fs.existsSync(f) ? `${name} present (withdrawn: ${s.withdrawn})` : `WARNING ${name} left out, withdrawn: ${s.withdrawn}`)
      continue
    }
    let prev: string | undefined // the pinned commit (release) while the head (latest release) is tried
    const pin = s.release ? 'release' : 'commit'
    if (latest && s.repo) {
      const head = s.release ? latestRelease(s.repo) : headCommit(s.repo)
      if (head !== s[pin]) { prev = s[pin]; s[pin] = head }
    }
    const file = sourceFile(cacheDir, name, s)
    const have = fs.existsSync(file) ? sha256(file) : ''
    if (!have || have !== s.sha256 || latest) {
      download(sourceUrl(s), file)
      const got = sha256(file)
      if (s.sha256 && got !== s.sha256) {
        if (!latest) throw new Error(`${name}: sha256 ${got} != pinned ${s.sha256} (run npm run upstream -- --dicts-latest to accept)`)
        console.log(`${name}: new content ${got}${prev ? ` (${prev} -> ${s[pin]})` : ''}`)
        changed = true
      } else if (prev && s.sha256) {
        console.log(`${name}: same content at ${s[pin]}, keeping ${prev}`)
        s[pin] = prev
      }
      if (!s.sha256) changed = true
      s.sha256 = got
      unpack(file)
    } else {
      if (file.endsWith('.zst') && !file.endsWith('.tar.zst') && !fs.existsSync(unpackedFile(cacheDir, name, s))) unpack(file)
      console.log(`${name} present`)
    }
  }
  fs.writeFileSync(lockFile, JSON.stringify(lock, null, 2) + '\n')
  output('dicts_changed', String(changed))
  return changed
}
