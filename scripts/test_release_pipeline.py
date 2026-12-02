"""Execute release source selection and registry guards without network access."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parents[1]
WORKFLOW = (ROOT / '.github/workflows/release.yml').read_text()
REVISION = 'a' * 40
DIGESTS = {'amd64': 'sha256:' + 'b' * 64, 'arm64': 'sha256:' + 'c' * 64}
INDEX = {'schemaVersion': 2, 'digest': 'sha256:' + 'd' * 64,
         'manifests': [{'platform': {'os': 'linux', 'architecture': arch}, 'digest': digest}
                       for arch, digest in DIGESTS.items()]}


def job(name, workflow=WORKFLOW):
    return re.search(r'^  ' + name + r':\n(.*?)(?=^  [\w-]+:|\Z)', workflow, re.M | re.S)[1]


def script(name, step, workflow=WORKFLOW):
    block = job(name, workflow).split(step, 1)[1].split('        run: |\n', 1)[1]
    return textwrap.dedent(re.split(r'\n(?=      - |  [\w-]+:)', block, maxsplit=1)[0])


class PipelineTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.bin = self.root / 'tools'
        self.bin.mkdir()
        self.env = os.environ | {'PATH': str(self.bin) + os.pathsep + os.environ['PATH'],
                                 'GITHUB_REPOSITORY': 'Example/Pocketmark',
                                 'GITHUB_OUTPUT': str(self.root / 'output'),
                                 'REVISION': REVISION, 'GH_TOKEN': 'synthetic',
                                 'EVENT': 'pull_request', 'MERGE_SHA': REVISION,
                                 'PR_NUMBER': '42', 'PUBLISH': 'true', 'REQUESTED_TAG': ''}
        (self.root / 'version.txt').write_text('1.2.3\n')

    def tool(self, name, source):
        path = self.bin / name
        path.write_text('#!' + shutil.which('python3') + '\n' + textwrap.dedent(source))
        path.chmod(0o755)

    def execute(self, source, **env):
        return subprocess.run(['bash', '-e', '-o', 'pipefail', '-c', source], cwd=self.root,
                              env=self.env | env, capture_output=True, text=True, timeout=10)

    def outputs(self):
        path = self.root / 'output'
        return dict(line.split('=', 1) for line in path.read_text().splitlines()) if path.exists() else {}

    def select(self, **env):
        self.tool('git', """
            import os, sys
            if sys.argv[1] == 'rev-parse': print(os.environ['REVISION'])
            elif sys.argv[1:3] == ['merge-base', '--is-ancestor']: sys.exit(0)
            else: sys.exit(99)
        """)
        return self.execute(script('source', '- id: source'), **env)

    def test_merged_release_uses_event_sha_without_api_lookup(self):
        result = self.select()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.outputs(), {'revision': REVISION, 'tag': 'v1.2.3',
                                         'pr': '42', 'publish': 'true', 'image': 'ghcr.io/example/pocketmark'})

    def test_checkout_must_match_native_merge_sha(self):
        result = self.select(MERGE_SHA='e' * 40)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.outputs(), {})

    def test_manual_verification_does_not_publish(self):
        result = self.select(EVENT='workflow_dispatch', PUBLISH='false')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.outputs()['publish'], 'false')
        self.assertEqual(self.outputs()['tag'], '')

    def test_manual_publication_requires_matching_stable_tag(self):
        for tag in ('', 'main', 'v01.2.3', 'v1.2.3-rc1', 'v1.2.4', 'v1.2.3\ninjected=true'):
            with self.subTest(tag=tag):
                result = self.select(EVENT='workflow_dispatch', REQUESTED_TAG=tag)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(self.outputs(), {})
        result = self.select(EVENT='workflow_dispatch', REQUESTED_TAG='v1.2.3')
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_release_please_is_scoped_to_the_tested_pr(self):
        self.tool('git', 'import sys; sys.exit(1)')
        self.tool('gh', '''
            import json, sys
            from pathlib import Path
            with Path('commands').open('a') as out: out.write(json.dumps(sys.argv[1:]) + '\\n')
        ''')
        self.tool('npm', '''
            import json, sys
            from pathlib import Path
            if sys.argv[1] == 'exec':
                Path('release-please-args').write_text(json.dumps(sys.argv[2:]))
        ''')
        result = self.execute(script('tag', '- name: Create only'), RELEASE_TAG='v1.2.3', PR_NUMBER='42')
        self.assertEqual(result.returncode, 0, result.stderr)
        args = json.loads((self.root / 'release-please-args').read_text())
        self.assertIn('github-release', args)
        self.assertEqual(args[args.index('--label') + 1], 'autorelease: pending,tested:' + REVISION)
        commands = [json.loads(line) for line in (self.root / 'commands').read_text().splitlines()]
        self.assertIn(['pr', 'edit', '42', '--add-label', 'tested:' + REVISION], commands)
        self.assertFalse(any(command[:2] == ['release', 'create'] for command in commands))

    def test_tag_cannot_bypass_checks_and_publication_joins_both_branches(self):
        self.assertIn('needs: [source, checks]', job('tag'))
        self.assertNotIn('if: always()', job('tag'))
        self.assertIn('needs: [source, images, github]', job('index'))
        self.assertNotIn('if: always()', job('index'))

    def scope(self, files=(), pr='42', release_head='', changed_files='', expect_failure=False):
        """Run the Changes job against a synthetic GitHub file listing.

        A file is a name or a (name, previous name) pair. The stub answers both API shapes
        and applies the workflow's own --jq filter with the real jq.
        """
        self.tool('gh', """
            import json, os, subprocess, sys
            args = sys.argv[1:]
            open('gh-args', 'w').write(' '.join(args))
            if os.environ['GH_FAILS']: sys.exit(1)
            files = json.loads(os.environ['GH_FILES'])
            if '--jq' in args:
                sys.exit(subprocess.run(['jq', '-r', args[args.index('--jq') + 1]],
                                        input=json.dumps(files), text=True).returncode)
            print(json.dumps({'files': files}))
        """)
        ci = (ROOT / '.github/workflows/ci.yml').read_text()
        listing = [{'filename': f} if isinstance(f, str) else {'filename': f[0], 'previous_filename': f[1]}
                   for f in files]
        (self.root / 'output').unlink(missing_ok=True)
        result = self.execute(script('changes', '- name: Select the validation scope', ci),
                              REPO='Example/Pocketmark', PR_NUMBER=pr, RELEASE_HEAD=release_head,
                              CHANGED_FILES=changed_files or str(len(listing)), BASE='main',
                              GH_FILES=json.dumps(listing), GH_FAILS='1' if expect_failure else '',
                              GITHUB_STEP_SUMMARY=os.devnull)
        if expect_failure:
            self.assertNotEqual(result.returncode, 0)
            return self.outputs()
        self.assertEqual(result.returncode, 0, result.stderr)
        outputs = self.outputs()
        return outputs['scope'], json.loads(outputs['archs'])

    def test_ci_scope_follows_the_changed_files(self):
        both, amd64 = ['amd64', 'arm64'], ['amd64']
        cases = {
            ('docs/CI.md', 'README.md', '.github/pull_request_template.md'): ('none', both),
            ('.github/workflows/release.yml', 'docs/CI.md'): ('light', both),
            ('.github/renovate.json5',): ('light', both),
            ('.github/workflows/renovate-config.yml', '.pre-commit-config.yaml'): ('light', both),
            ('version.txt', '.release-please-manifest.json', 'CHANGELOG.md'): ('light', both),
            ('internal/server/server.go', 'docs/API.md'): ('full', amd64),
            ('frontend/src/App.tsx',): ('full', amd64),
            ('go.mod', 'go.sum'): ('full', both),
            ('frontend/package-lock.json',): ('full', both),
            ('.github/workflows/ci.yml', '.github/workflows/release.yml'): ('full', both),
            ('internal/capture/probe_arm64.go',): ('full', both),
            ('internal/capture/probe_amd64.s',): ('full', both),
            # Shipped Markdown, CodeQL configuration and lookalike names are code.
            ('internal/webui/static/help.md',): ('full', amd64),
            ('extension/README.md',): ('full', amd64),
            ('.github/codeql.yml',): ('full', amd64),
            ('docs/notes.md', 'internal/store/store.go'): ('full', amd64),
            ('Dockerfile',): ('full', amd64),
            ('internal/version.txt',): ('full', amd64),
            ('.github/workflows/release.yml.bak',): ('full', amd64),
            ('.github/workflows/nested/release.yml',): ('full', amd64),
            # A source renamed to a document or to tooling still counts as that source.
            (('docs/server.md', 'internal/server/server.go'),): ('full', amd64),
            (('version.txt', 'go.mod'),): ('full', both),
            (('docs/CI.md', 'docs/OLD.md'),): ('none', both),
        }
        for files, expected in cases.items():
            with self.subTest(files=files):
                self.assertEqual(self.scope(files), expected)
        args = (self.root / 'gh-args').read_text()
        self.assertIn('--paginate repos/Example/Pocketmark/pulls/42/files', args)

    def test_ci_scope_is_full_when_the_pull_request_listing_is_capped(self):
        self.assertEqual(self.scope(['docs/CI.md'], changed_files='2999')[0], 'none')
        self.assertEqual(self.scope(['docs/CI.md'], changed_files='3000'), ('full', ['amd64', 'arm64']))

    def test_ci_scope_is_full_without_a_pull_request_or_release_branch(self):
        # The stub would classify this as Markdown-only if the listing were consulted.
        self.assertEqual(self.scope(['docs/CI.md'], pr=''), ('full', ['amd64', 'arm64']))

    def test_ci_scope_of_a_dispatched_release_branch_uses_its_comparison(self):
        version = ['CHANGELOG.md', 'version.txt', '.release-please-manifest.json']
        self.assertEqual(self.scope(version, pr='', release_head=REVISION)[0], 'light')
        self.assertIn('compare/main...' + REVISION, (self.root / 'gh-args').read_text())
        self.assertEqual(self.scope(version + ['cmd/pocketmark/main.go'], pr='', release_head=REVISION)[0], 'full')
        self.assertEqual(self.scope([('version.txt', 'cmd/pocketmark/main.go')], pr='', release_head=REVISION)[0], 'full')
        # An empty or truncated comparison never shrinks the scope.
        self.assertEqual(self.scope([], pr='', release_head=REVISION)[0], 'full')
        self.assertEqual(self.scope(['docs/CI.md'] * 299, pr='', release_head=REVISION)[0], 'none')
        self.assertEqual(self.scope(['docs/CI.md'] * 300, pr='', release_head=REVISION)[0], 'full')

    def test_ci_scope_fails_closed_when_the_file_listing_fails(self):
        for env in ({'pr': '42'}, {'pr': '', 'release_head': REVISION}):
            with self.subTest(env=env):
                self.assertEqual(self.scope(['docs/CI.md'], expect_failure=True, **env), {})

    def test_ci_jobs_run_only_in_their_scope(self):
        ci = (ROOT / '.github/workflows/ci.yml').read_text()
        for name in ('quality', 'security'):
            self.assertIn("if: needs.changes.outputs.scope != 'none'", job(name, ci))
        for name in ('sast', 'test', 'extension'):
            self.assertIn("if: needs.changes.outputs.scope == 'full'", job(name, ci))
        # Workflow and release script regressions must stay in a job that light changes run.
        self.assertIn("unittest discover -s scripts -p 'test_*.py'", job('quality', ci))
        self.assertIn('scripts/test_*_expressions.mjs', job('quality', ci))

    def test_ci_gate_rejects_failed_cancelled_and_skipped_validations(self):
        ci = (ROOT / '.github/workflows/ci.yml').read_text()
        command = script('gate', '- name: Require every validation job to succeed', ci)
        light, heavy = ('quality', 'security'), ('sast', 'test', 'extension')

        def run(scope='full', event='pull_request', called='false', **results):
            needs = {name: {'result': 'success'} for name in ('changes', 'title') + light + heavy}
            for name, status in results.items():
                needs[name] = {'result': status}
            return self.execute(command, RESULTS=json.dumps(needs), SCOPE=scope, EVENT=event,
                                CALLED=called).returncode == 0

        skipped = lambda *names: {name: 'skipped' for name in names}
        self.assertTrue(run())
        for name in ('changes', 'title') + light + heavy:
            for status in ('failure', 'cancelled', 'skipped'):
                with self.subTest(job=name, status=status):
                    self.assertFalse(run(**{name: status}))
        # A failed or cancelled job fails the gate in every scope, whichever job it is.
        for scope in ('none', 'light', ''):
            for name in light + heavy:
                for status in ('failure', 'cancelled'):
                    with self.subTest(scope=scope, job=name, status=status):
                        self.assertFalse(run(scope=scope, **{name: status}))
        # Markdown-only PRs skip every validation job but still need the title check.
        self.assertTrue(run(scope='none', **skipped(*light, *heavy)))
        self.assertFalse(run(scope='none', title='failure', **skipped(*light, *heavy)))
        # Light changes skip the heavy jobs only: Quality and Security stay required.
        self.assertTrue(run(scope='light', **skipped(*heavy)))
        for name in light:
            with self.subTest(job=name, status='skipped on a light change'):
                self.assertFalse(run(scope='light', **skipped(name, *heavy)))
        # A missing scope never authorizes a skipped job.
        self.assertFalse(run(scope='', **skipped(*heavy)))
        # A release validation (reusable call) accepts nothing but the full scope.
        self.assertTrue(run(called='true'))
        self.assertFalse(run(called='true', scope='light', **skipped(*heavy)))
        self.assertFalse(run(called='true', scope='light'))
        self.assertFalse(run(called='true', scope='none', **skipped(*light, *heavy)))
        self.assertIn("CALLED: ${{ inputs.revision != '' }}", job('gate', ci))
        # The title job only runs on pull requests.
        self.assertTrue(run(event='schedule', title='skipped'))
        self.assertTrue(run(scope='light', event='workflow_dispatch', title='skipped', **skipped(*heavy)))
        self.assertFalse(run(event='pull_request', title='skipped'))

    def test_tag_sha_must_match_the_tested_revision_before_any_build(self):
        self.tool('git', '''
            import os, sys
            if sys.argv[1] == 'rev-parse': print(os.environ['TAG_REVISION'])
            elif sys.argv[1] != 'fetch': sys.exit(99)
        ''')
        self.tool('gh', '''
            import os, sys
            if sys.argv[1:3] == ['auth', 'setup-git']: sys.exit(0)
            if os.environ.get('RELEASE_ERROR'):
                print(os.environ['RELEASE_ERROR'], file=sys.stderr)
                sys.exit(1)
            print(os.environ['RELEASE_STATE'])
        ''')
        release = {'tagName': 'v1.2.3', 'isDraft': False, 'isPrerelease': False}
        source = script('tag', '- name: Verify the tested tag')
        result = self.execute(source, RELEASE_TAG='v1.2.3', TAG_REVISION='e' * 40,
                              RELEASE_STATE=json.dumps(release))
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(self.outputs(), {})
        result = self.execute(source, RELEASE_TAG='v1.2.3', TAG_REVISION=REVISION,
                              RELEASE_STATE=json.dumps(release))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.outputs()['published'], 'true')
        for error, expected in [('release not found', 0), ('HTTP 403: Forbidden', 1),
                                ('HTTP 404: repository not found', 1), ('TLS handshake timeout', 1)]:
            with self.subTest(error=error):
                (self.root / 'output').unlink(missing_ok=True)
                result = self.execute(source, RELEASE_TAG='v1.2.3', TAG_REVISION=REVISION,
                                      RELEASE_ERROR=error)
                self.assertEqual(result.returncode, expected, result.stderr)
                self.assertEqual(self.outputs(), {'published': 'false'} if expected == 0 else {})

    def test_image_recovery_uses_workflow_recipe_and_preserves_release_binary(self):
        (self.root / 'image-input').mkdir()
        binary = self.root / 'image-input/pocketmark'
        binary.write_bytes(b'published release binary')
        (self.root / 'Dockerfile').write_text('FROM vulnerable-tag-recipe\n')
        self.tool('gh', '''
            import json, sys
            from pathlib import Path
            Path('recipe-request').write_text(json.dumps(sys.argv[1:]))
            print('FROM patched-workflow-recipe')
        ''')
        workflow_revision = 'e' * 40
        result = self.execute(script('images', '- name: Stage the same binary'),
                              WORKFLOW_REVISION=workflow_revision)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / 'release-image/pocketmark').read_bytes(), binary.read_bytes())
        self.assertEqual((self.root / 'release-image/Dockerfile').read_text(), 'FROM patched-workflow-recipe\n')
        request = json.loads((self.root / 'recipe-request').read_text())
        self.assertIn(f'repos/Example/Pocketmark/contents/Dockerfile?ref={workflow_revision}', request)

    def publish_index(self, index=None, error=''):
        (self.root / 'index-fixture.json').write_text(json.dumps(INDEX if index is None else index))
        digests = self.root / 'digests'
        digests.mkdir(exist_ok=True)
        for arch, digest in DIGESTS.items():
            (digests / arch).write_text(digest + '\n')
        self.tool('docker', '''
            import os, sys
            from pathlib import Path
            if sys.argv[1:4] == ['buildx', 'imagetools', 'inspect']:
                if os.environ['INSPECT_ERROR'] and not Path('created').exists():
                    print(os.environ['INSPECT_ERROR'], file=sys.stderr)
                    sys.exit(1)
                print(Path('index-fixture.json').read_text())
            elif sys.argv[1:4] == ['buildx', 'imagetools', 'create']:
                Path('created').touch()
            else: sys.exit(99)
        ''')
        return self.execute(script('index', '- id: publish'), INSPECT_ERROR=error,
                            IMAGE='ghcr.io/example/pocketmark', RELEASE_TAG='v1.2.3')

    def test_missing_index_is_created_from_tested_digests(self):
        result = self.publish_index(error='manifest unknown')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue((self.root / 'created').exists())
        self.assertEqual(self.outputs()['digest'], INDEX['digest'])

    def test_matching_existing_index_is_never_replaced(self):
        result = self.publish_index()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse((self.root / 'created').exists())

    def test_registry_auth_and_network_errors_never_allow_creation(self):
        for error in ('failed to authorize: 404 not found', 'unauthorized', 'TLS handshake timeout'):
            with self.subTest(error=error):
                result = self.publish_index(error=error)
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse((self.root / 'created').exists())

    def test_different_or_incomplete_existing_indexes_are_rejected(self):
        for manifests in (INDEX['manifests'][:1], INDEX['manifests'] * 2,
                          [INDEX['manifests'][0]] * 2,
                          [INDEX['manifests'][0], INDEX['manifests'][1] | {'digest': 'sha256:' + 'e' * 64}]):
            with self.subTest(manifests=manifests):
                result = self.publish_index(INDEX | {'manifests': manifests})
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse((self.root / 'created').exists())


if __name__ == '__main__':
    unittest.main()
