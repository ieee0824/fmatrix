#!/usr/bin/env python3
"""Recalculate two complete block product series, with order and load checks."""
import argparse
from pathlib import Path
import sys
import math
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs

ROOT=pairs.ROOT
BASE=ROOT/'results'/'starbench'
SEEDS=(9701,9702)
FAMILIES={'cross-04','cross-08','cross-16','cross-24','cross-32','cross-48',
          'joined-3-16','joined-4-08','joined-5-08',
          'noise-32','shuffled-32','kron-32','separable-32','row-32','column-32'}
BASELINES={'dense','bsr','kron','outer'}
POLICIES={'mixed','rows','cols','separate','kind','peel','degree'}

def inventory():
    cases={}
    for row in pairs.table(BASE/'counts.csv'):
        case=row['case']
        plans=cases.setdefault(case,{})
        name=row['method']
        pairs.require(name not in plans,row)
        plans[name]=row
    pairs.require(set(cases)==FAMILIES,'roster')
    for case,plans in cases.items():
        expected=POLICIES|{'dense','bsr'}
        if case in {'kron-32','separable-32'}:expected.add('kron')
        if case=='separable-32':expected.add('outer')
        pairs.require(set(plans)==expected,case)
        for row in plans.values():
            pairs.require(row['fp64']==('false' if case=='cross-48' else 'true'),case)
            for col in ('group','m','k','tile'):
                pairs.require(row[col]==plans['dense'][col],case)
        if case.startswith('cross-'):
            b=int(plans['dense']['tile'])
            d=plans['mixed']
            pairs.require((int(d['applies']),int(d['multiplies']),int(d['adds']))==
                          (2*b,3*b**3,3*b*b*(b-1)),case)
    return cases

def roster(cases,phase):
    out={}
    for case,plans in cases.items():
        methods=set(plans)|{'duplicate'}
        if plans['dense']['fp64']=='true':methods.add('blas')
        if phase=='setup':
            methods.remove('dense')
            methods.add('grid')
        for n in ((0,) if phase=='setup' else (1,4)):out[case,n]=methods
    return out

def analyze(cases,phase,src,plain):
    expected=roster(cases,phase)
    call=lambda seed: (src/f'star97-{phase}-{seed}.csv' if plain else
                       src/'raw'/f'{phase}-{seed}.csv.gz')
    runs=[pairs.load_schedule(call(seed),phase,seed,cases,expected,12) for seed in SEEDS]
    t,p,b=pairs.summarize(cases,runs,phase,'mixed',{'mixed'},BASELINES)
    yield 'times',t
    yield 'paired',p
    if phase=='product':
        yield 'known',b
        yield 'all',pairs.summarize(cases,runs,phase,'mixed',{'mixed'},
                                    BASELINES|(POLICIES-{'mixed'}))[2]

def recovery(product_times,product,setup,setup_pairs):
    for r in product:
        if r['method']!='mixed' or r['reference'] in ('duplicate','blas'):continue
        case=r['case']
        by={i['method']:i for i in setup if i['case']==case}
        ref=r['reference']
        st=next((s for s in setup_pairs if s['case']==case and s['method']=='mixed' and s['reference']==ref),None)
        d={k:r[k] for k in ('case','group','m','k','n','method','reference','result')}
        for j in ('1','2'):
            mixed=next(i for i in product_times if i['case']==case and i['n']==r['n'] and i['method']=='mixed')
            other=next(i for i in product_times if i['case']==case and i['n']==r['n'] and i['method']==ref)

            key='wall'+j
            diff=by['mixed'][key]-(by[ref][key] if ref!='dense' else 0)
            saved=other[key]-mixed[key]
            valid=(r['result']=='faster' and by['mixed']['guard'+j] and
                   by['mixed']['kept'+j]>=6 and
                   (ref=='dense' or st['kept'+j]>=6))
            d['setup_extra_ns'+j]=diff
            d['per_product_saved_ns'+j]=saved
            d['estimated_repeat'+j]=max(1,math.floor(diff/saved)+1) if saved>0 else ''
            d['supported'+j]=int(valid and saved>0)
        yield d

def main():
    ap=argparse.ArgumentParser()
    ap.add_argument('--check',action='store_true')
    ap.add_argument('--from-build',action='store_true')
    ap.add_argument('--phase',choices=['product','setup'])
    ap.add_argument('--out',type=Path,default=BASE)
    args=ap.parse_args()
    cases=inventory()
    src=ROOT/'build' if args.from_build else BASE
    out={}
    for phase in ('product','setup'):
        if args.phase and phase!=args.phase:continue
        for name,rows in analyze(cases,phase,src,args.from_build):
            key=phase+'_'+name
            out[key]=rows
            pairs.emit(rows,args.out/(key+'.csv'),args.check)
    if not args.phase:
        rows=list(recovery(out['product_times'],out['product_paired'],out['setup_times'],out['setup_paired']))
        pairs.emit(rows,args.out/'recovery.csv',args.check)

if __name__=='__main__':
    main()
