"""Módulo vazio no lugar do scikit-learn (só usado em verificadores customizados do openWakeWord)."""
import importlib.abc, importlib.machinery, sys, types

class _Fake(types.ModuleType):
    __path__ = []
    def __getattr__(self, name):
        if name.startswith("__"):
            raise AttributeError(name)
        return object

class _Finder(importlib.abc.MetaPathFinder, importlib.abc.Loader):
    def find_spec(self, fullname, path, target=None):
        if fullname == "sklearn" or fullname.startswith("sklearn."):
            return importlib.machinery.ModuleSpec(fullname, self, is_package=True)
        return None
    def create_module(self, spec):
        return _Fake(spec.name)
    def exec_module(self, module):
        pass

sys.meta_path.insert(0, _Finder())
