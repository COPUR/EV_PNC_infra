import pathlib, sys, unittest
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / 'tools'))
import validate_platform_infra
class PlatformInfraTest(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(validate_platform_infra.validate(), [])
if __name__ == '__main__':
    unittest.main()
