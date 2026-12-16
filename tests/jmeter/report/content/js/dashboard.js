/*
   Licensed to the Apache Software Foundation (ASF) under one or more
   contributor license agreements.  See the NOTICE file distributed with
   this work for additional information regarding copyright ownership.
   The ASF licenses this file to You under the Apache License, Version 2.0
   (the "License"); you may not use this file except in compliance with
   the License.  You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/
var showControllersOnly = false;
var seriesFilter = "";
var filtersOnlySampleSeries = true;

/*
 * Add header in statistics table to group metrics by category
 * format
 *
 */
function summaryTableHeader(header) {
    var newRow = header.insertRow(-1);
    newRow.className = "tablesorter-no-sort";
    var cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Requests";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 3;
    cell.innerHTML = "Executions";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 7;
    cell.innerHTML = "Response Times (ms)";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 1;
    cell.innerHTML = "Throughput";
    newRow.appendChild(cell);

    cell = document.createElement('th');
    cell.setAttribute("data-sorter", false);
    cell.colSpan = 2;
    cell.innerHTML = "Network (KB/sec)";
    newRow.appendChild(cell);
}

/*
 * Populates the table identified by id parameter with the specified data and
 * format
 *
 */
function createTable(table, info, formatter, defaultSorts, seriesIndex, headerCreator) {
    var tableRef = table[0];

    // Create header and populate it with data.titles array
    var header = tableRef.createTHead();

    // Call callback is available
    if(headerCreator) {
        headerCreator(header);
    }

    var newRow = header.insertRow(-1);
    for (var index = 0; index < info.titles.length; index++) {
        var cell = document.createElement('th');
        cell.innerHTML = info.titles[index];
        newRow.appendChild(cell);
    }

    var tBody;

    // Create overall body if defined
    if(info.overall){
        tBody = document.createElement('tbody');
        tBody.className = "tablesorter-no-sort";
        tableRef.appendChild(tBody);
        var newRow = tBody.insertRow(-1);
        var data = info.overall.data;
        for(var index=0;index < data.length; index++){
            var cell = newRow.insertCell(-1);
            cell.innerHTML = formatter ? formatter(index, data[index]): data[index];
        }
    }

    // Create regular body
    tBody = document.createElement('tbody');
    tableRef.appendChild(tBody);

    var regexp;
    if(seriesFilter) {
        regexp = new RegExp(seriesFilter, 'i');
    }
    // Populate body with data.items array
    for(var index=0; index < info.items.length; index++){
        var item = info.items[index];
        if((!regexp || filtersOnlySampleSeries && !info.supportsControllersDiscrimination || regexp.test(item.data[seriesIndex]))
                &&
                (!showControllersOnly || !info.supportsControllersDiscrimination || item.isController)){
            if(item.data.length > 0) {
                var newRow = tBody.insertRow(-1);
                for(var col=0; col < item.data.length; col++){
                    var cell = newRow.insertCell(-1);
                    cell.innerHTML = formatter ? formatter(col, item.data[col]) : item.data[col];
                }
            }
        }
    }

    // Add support of columns sort
    table.tablesorter({sortList : defaultSorts});
}

$(document).ready(function() {

    // Customize table sorter default options
    $.extend( $.tablesorter.defaults, {
        theme: 'blue',
        cssInfoBlock: "tablesorter-no-sort",
        widthFixed: true,
        widgets: ['zebra']
    });

    var data = {"OkPercent": 100.0, "KoPercent": 0.0};
    var dataset = [
        {
            "label" : "FAIL",
            "data" : data.KoPercent,
            "color" : "#FF6347"
        },
        {
            "label" : "PASS",
            "data" : data.OkPercent,
            "color" : "#9ACD32"
        }];
    $.plot($("#flot-requests-summary"), dataset, {
        series : {
            pie : {
                show : true,
                radius : 1,
                label : {
                    show : true,
                    radius : 3 / 4,
                    formatter : function(label, series) {
                        return '<div style="font-size:8pt;text-align:center;padding:2px;color:white;">'
                            + label
                            + '<br/>'
                            + Math.round10(series.percent, -2)
                            + '%</div>';
                    },
                    background : {
                        opacity : 0.5,
                        color : '#000'
                    }
                }
            }
        },
        legend : {
            show : true
        }
    });

    // Creates APDEX table
    createTable($("#apdexTable"), {"supportsControllersDiscrimination": true, "overall": {"data": [0.9974489795918368, 500, 1500, "Total"], "isController": false}, "titles": ["Apdex", "T (Toleration threshold)", "F (Frustration threshold)", "Label"], "items": [{"data": [1.0, 500, 1500, "0.2 setup: gateway healthz"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue join (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask (quota_exceeded 200 - expected per-user limit)"], "isController": false}, {"data": [1.0, 500, 1500, "3.1 hold"], "isController": false}, {"data": [1.0, 500, 1500, "3.4 payment create"], "isController": false}, {"data": [1.0, 500, 1500, "4.2 AI result poll"], "isController": false}, {"data": [1.0, 500, 1500, "5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0"], "isController": false}, {"data": [1.0, 500, 1500, "2.1 queue join (waiter)"], "isController": false}, {"data": [0.0, 500, 1500, "0.1 setup: guard target + JWT fixture self-test"], "isController": false}, {"data": [1.0, 500, 1500, "3.0 queue status (buyer)"], "isController": false}, {"data": [1.0, 500, 1500, "3.2 hold replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "3.6 sandbox webhook"], "isController": false}, {"data": [1.0, 500, 1500, "3.7 order (await ISSUED)"], "isController": false}, {"data": [1.0, 500, 1500, "3.8 checkout verdict: ISSUED"], "isController": false}, {"data": [1.0, 500, 1500, "3.3 order (amount)"], "isController": false}, {"data": [1.0, 500, 1500, "3.5 payment replay (same Idempotency-Key)"], "isController": false}, {"data": [1.0, 500, 1500, "2.2 queue status (poll)"], "isController": false}, {"data": [1.0, 500, 1500, "4.1 AI ask"], "isController": false}, {"data": [1.0, 500, 1500, "1.1 queue join (spike)"], "isController": false}, {"data": [1.0, 500, 1500, "0.3 setup: availability (ticket type)"], "isController": false}]}, function(index, item){
        switch(index){
            case 0:
                item = item.toFixed(3);
                break;
            case 1:
            case 2:
                item = formatDuration(item);
                break;
        }
        return item;
    }, [[0, 0]], 3);

    // Create statistics table
    createTable($("#statisticsTable"), {"supportsControllersDiscrimination": true, "overall": {"data": ["Total", 392, 0, 0.0, 14.678571428571429, 0, 1894, 7.0, 17.0, 22.0, 51.06999999999999, 5.579356381388862, 2.3701645429767004, 5.338687147731963], "isController": false}, "titles": ["Label", "#Samples", "FAIL", "Error %", "Average", "Min", "Max", "Median", "90th pct", "95th pct", "99th pct", "Transactions/s", "Received", "Sent"], "items": [{"data": ["0.2 setup: gateway healthz", 1, 0, 0.0, 73.0, 73, 73, 73.0, 73.0, 73.0, 73.0, 13.698630136986301, 2.2741866438356166, 3.545055650684932], "isController": false}, {"data": ["3.0 queue join (buyer)", 5, 0, 0.0, 17.8, 12, 29, 16.0, 29.0, 29.0, 29.0, 1.365001365001365, 0.8797860360360361, 1.3562035046410048], "isController": false}, {"data": ["4.1 AI ask (quota_exceeded 200 - expected per-user limit)", 10, 0, 0.0, 6.800000000000001, 6, 8, 6.5, 8.0, 8.0, 8.0, 3.1756113051762465, 7.994849555414417, 2.5705705184185454], "isController": false}, {"data": ["3.1 hold", 5, 0, 0.0, 26.6, 24, 34, 25.0, 34.0, 34.0, 34.0, 1.7421602787456445, 0.6771287020905923, 2.1348268728222997], "isController": false}, {"data": ["3.4 payment create", 5, 0, 0.0, 21.6, 16, 29, 22.0, 29.0, 29.0, 29.0, 1.9127773527161438, 1.2582488523335884, 2.0256013293802604], "isController": false}, {"data": ["4.2 AI result poll", 50, 0, 0.0, 7.340000000000001, 6, 10, 7.0, 8.899999999999999, 9.0, 10.0, 2.5162296814453224, 1.0691518890594334, 1.8277066768154597], "isController": false}, {"data": ["5.1 invariants: holds_ok <= quota, idem_mismatch == 0, ai_429 == 0", 1, 0, 0.0, 48.0, 48, 48, 48.0, 48.0, 48.0, 48.0, 20.833333333333332, 1.2003580729166667, 0.0], "isController": false}, {"data": ["2.1 queue join (waiter)", 10, 0, 0.0, 15.399999999999999, 10, 34, 13.0, 32.60000000000001, 34.0, 34.0, 2.382654276864427, 1.5356951393852751, 2.3980112282582797], "isController": false}, {"data": ["0.1 setup: guard target + JWT fixture self-test", 1, 0, 0.0, 1894.0, 1894, 1894, 1894.0, 1894.0, 1894.0, 1894.0, 0.5279831045406547, 0.0, 0.0], "isController": false}, {"data": ["3.0 queue status (buyer)", 5, 0, 0.0, 6.0, 5, 7, 6.0, 7.0, 7.0, 7.0, 1.6616816218012629, 0.6896627824858758, 1.7976668951478898], "isController": false}, {"data": ["3.2 hold replay (same Idempotency-Key)", 5, 0, 0.0, 10.8, 9, 15, 10.0, 15.0, 15.0, 15.0, 1.8083182640144664, 0.7505227169981916, 2.215896247739602], "isController": false}, {"data": ["3.6 sandbox webhook", 5, 0, 0.0, 16.2, 12, 20, 17.0, 20.0, 20.0, 20.0, 1.966955153422502, 0.8259674960660898, 0.95620144079465], "isController": false}, {"data": ["3.7 order (await ISSUED)", 5, 0, 0.0, 9.6, 8, 11, 10.0, 11.0, 11.0, 11.0, 2.092050209205021, 2.1684590742677825, 1.4950804131799162], "isController": false}, {"data": ["3.8 checkout verdict: ISSUED", 5, 0, 0.0, 20.999999999999996, 0, 52, 1.0, 52.0, 52.0, 52.0, 2.1026072329688814, 0.0020533273759461733, 0.0], "isController": false}, {"data": ["3.3 order (amount)", 5, 0, 0.0, 8.6, 6, 11, 9.0, 11.0, 11.0, 11.0, 1.8747656542932134, 1.6250410104986879, 1.33979834551931], "isController": false}, {"data": ["3.5 payment replay (same Idempotency-Key)", 5, 0, 0.0, 10.4, 8, 13, 10.0, 13.0, 13.0, 13.0, 1.9485580670303975, 1.3331638493764615, 2.063492546765394], "isController": false}, {"data": ["2.2 queue status (poll)", 198, 0, 0.0, 6.378787878787877, 4, 19, 6.0, 8.0, 9.049999999999983, 12.069999999999936, 3.1117397454031117, 0.751936242731416, 3.40679575770077], "isController": false}, {"data": ["4.1 AI ask", 50, 0, 0.0, 16.160000000000004, 12, 24, 16.0, 19.0, 20.89999999999999, 24.0, 2.4998750062496873, 1.2257687896855156, 2.0202114894255288], "isController": false}, {"data": ["1.1 queue join (spike)", 20, 0, 0.0, 16.299999999999997, 11, 35, 14.0, 33.500000000000014, 34.95, 35.0, 4.610419548178885, 2.9715594744121714, 4.625727581834947], "isController": false}, {"data": ["0.3 setup: availability (ticket type)", 1, 0, 0.0, 10.0, 10, 10, 10.0, 10.0, 10.0, 10.0, 100.0, 53.515625, 30.95703125], "isController": false}]}, function(index, item){
        switch(index){
            // Errors pct
            case 3:
                item = item.toFixed(2) + '%';
                break;
            // Mean
            case 4:
            // Mean
            case 7:
            // Median
            case 8:
            // Percentile 1
            case 9:
            // Percentile 2
            case 10:
            // Percentile 3
            case 11:
            // Throughput
            case 12:
            // Kbytes/s
            case 13:
            // Sent Kbytes/s
                item = item.toFixed(2);
                break;
        }
        return item;
    }, [[0, 0]], 0, summaryTableHeader);

    // Create error table
    createTable($("#errorsTable"), {"supportsControllersDiscrimination": false, "titles": ["Type of error", "Number of errors", "% in errors", "% in all samples"], "items": []}, function(index, item){
        switch(index){
            case 2:
            case 3:
                item = item.toFixed(2) + '%';
                break;
        }
        return item;
    }, [[1, 1]]);

        // Create top5 errors by sampler
    createTable($("#top5ErrorsBySamplerTable"), {"supportsControllersDiscrimination": false, "overall": {"data": ["Total", 392, 0, "", "", "", "", "", "", "", "", "", ""], "isController": false}, "titles": ["Sample", "#Samples", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors", "Error", "#Errors"], "items": [{"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}, {"data": [], "isController": false}]}, function(index, item){
        return item;
    }, [[0, 0]], 0);

});
